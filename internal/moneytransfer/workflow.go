package moneytransfer

import (
	"errors"
	"time"

	"github.com/martavoi/temporal-money-transfer-demo/internal/moneytransfer/activities"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const MoneyTransferQueue = "money-transfer"

// defaultActivityOptions sets timeouts and the retry shape for every pay/sms
// activity. Non-retryable failures are signalled by activities themselves via
// temporal.NewNonRetryableApplicationError; the policy below intentionally has
// no NonRetryableErrorTypes list so activities remain the single source of
// truth for what is permanent vs transient.
//
// StartToCloseTimeout sits well above the inner http.Client.Timeout configured
// in cmd/worker/main.go, so a slow downstream surfaces as an HTTP timeout
// inside the activity (and is retried) rather than as a Temporal activity
// timeout.
func defaultActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2.0,
			MaximumInterval:    30 * time.Second,
		},
	}
}

// MoneyTransfer is the saga:
//
//	Reserve -> HoldWindow (cancel + compliance) -> Confirm -> Deposit -> SMS
//
// Terminal business state is returned as a TransferResult (status COMPLETED).
// A non-nil error is reserved for genuinely unexpected conditions (e.g. an
// unclassified activity error after retry exhaustion, panics, or post-deposit
// SMS failure where compensation is not possible).
//
// Compensation rules (mirrors the README table):
//
//	Reserve fails                       -> none
//	Cancelled in hold                   -> Release  -> Outcome=Cancelled
//	Compliance rejected (in or after)   -> Release  -> Outcome=Rejected
//	Confirm fails                       -> Release  -> Outcome or error
//	Deposit fails                       -> Refund   -> Outcome or error
//	SMS fails                           -> none     -> error (funds already moved)
func MoneyTransfer(ctx workflow.Context, req TransferRequest) (TransferResult, error) {
	ctx = workflow.WithActivityOptions(ctx, defaultActivityOptions())
	log := workflow.GetLogger(ctx)

	phase := PhaseReserving
	if err := workflow.SetQueryHandler(ctx, "phase", func() (string, error) {
		return string(phase), nil
	}); err != nil {
		return TransferResult{}, err
	}

	// Nil-typed receivers used purely for compile-time activity name lookup.
	// The Go SDK derives activity names from the method, never dereferences p/s.
	var p *activities.Pay
	var s *activities.SMS

	// release / refund run their pay activities on a disconnected context so
	// they still execute if the workflow is cancelled by Temporal. Failure to
	// compensate is logged; the workflow's outcome remains as decided by the
	// caller.
	release := func() {
		dctx, _ := workflow.NewDisconnectedContext(ctx)
		if cerr := workflow.ExecuteActivity(dctx, p.Release, activities.ReleaseInput{
			TransferID: req.ID,
			From:       req.From,
			Amount:     req.Amount,
		}).Get(dctx, nil); cerr != nil {
			log.Error("release failed", "error", cerr)
		}
	}
	refund := func() {
		dctx, _ := workflow.NewDisconnectedContext(ctx)
		if cerr := workflow.ExecuteActivity(dctx, p.Refund, activities.RefundInput{
			TransferID: req.ID,
			From:       req.From,
			Amount:     req.Amount,
		}).Get(dctx, nil); cerr != nil {
			log.Error("refund failed", "error", cerr)
		}
	}

	// Step 1: reserve funds on the sender. No compensation if this fails.
	if err := workflow.ExecuteActivity(ctx, p.Reserve, activities.ReserveInput{
		TransferID: req.ID,
		From:       req.From,
		Amount:     req.Amount,
	}).Get(ctx, nil); err != nil {
		var appErr *temporal.ApplicationError
		if errors.As(err, &appErr) {
			switch appErr.Type() {
			case activities.FailureInsufficientFunds:
				return TransferResult{Outcome: OutcomeInsufficientFunds, Reason: appErr.Message()}, nil
			case activities.FailureInvalidTransfer:
				return TransferResult{Outcome: OutcomeInvalidTransfer, Reason: appErr.Message()}, nil
			}
		}
		return TransferResult{}, err
	}

	// Step 2: hold window. Cancel and compliance signals are read in background
	// goroutines so the main workflow body stays a straight line.
	needsCompliance := req.Amount > req.ComplianceThreshold
	var decision Decision
	var cancelled bool

	workflow.Go(ctx, func(ctx workflow.Context) {
		workflow.GetSignalChannel(ctx, CancelSignal).Receive(ctx, nil)
		cancelled = true
	})
	workflow.Go(ctx, func(ctx workflow.Context) {
		workflow.GetSignalChannel(ctx, ComplianceSignal).Receive(ctx, &decision)
	})

	phase = PhaseHoldWindow
	_, _ = workflow.AwaitWithTimeout(ctx, req.HoldWindow, func() bool {
		return cancelled || decision == Rejected
	})

	if cancelled {
		log.Info("transfer cancelled by customer", "id", req.ID)
		phase = PhaseCompensating
		release()
		return TransferResult{Outcome: OutcomeCancelled, Reason: "cancelled by customer"}, nil
	}
	if decision == Rejected {
		log.Info("transfer rejected by compliance", "id", req.ID)
		phase = PhaseCompensating
		release()
		return TransferResult{Outcome: OutcomeRejected, Reason: "compliance"}, nil
	}

	// Step 3: hold has elapsed. If compliance is still required, wait for it.
	// Cancellation is no longer honoured past this point.
	if needsCompliance && decision == "" {
		phase = PhaseAwaitingCompliance
		_ = workflow.Await(ctx, func() bool { return decision != "" })
		if decision == Rejected {
			log.Info("transfer rejected by compliance", "id", req.ID)
			phase = PhaseCompensating
			release()
			return TransferResult{Outcome: OutcomeRejected, Reason: "compliance"}, nil
		}
	}

	// Step 4: confirm capture on the sender. On failure, release the reservation.
	phase = PhaseConfirming
	if err := workflow.ExecuteActivity(ctx, p.Confirm, activities.ConfirmInput{
		TransferID: req.ID,
		From:       req.From,
	}).Get(ctx, nil); err != nil {
		phase = PhaseCompensating
		release()
		var appErr *temporal.ApplicationError
		if errors.As(err, &appErr) && appErr.Type() == activities.FailureInvalidTransfer {
			return TransferResult{Outcome: OutcomeInvalidTransfer, Reason: appErr.Message()}, nil
		}
		return TransferResult{}, err
	}

	// Step 5: deposit to the recipient. On failure, refund the sender.
	phase = PhaseDepositing
	if err := workflow.ExecuteActivity(ctx, p.Deposit, activities.DepositInput{
		TransferID: req.ID,
		To:         req.To,
		Amount:     req.Amount,
	}).Get(ctx, nil); err != nil {
		phase = PhaseCompensating
		refund()
		var appErr *temporal.ApplicationError
		if errors.As(err, &appErr) && appErr.Type() == activities.FailureInvalidTransfer {
			return TransferResult{Outcome: OutcomeInvalidTransfer, Reason: appErr.Message()}, nil
		}
		return TransferResult{}, err
	}

	// Step 6: notify the recipient. No compensation: funds have already moved,
	// so an SMS failure surfaces as a true workflow error rather than an outcome.
	phase = PhaseNotifying
	if err := workflow.ExecuteActivity(ctx, s.Send, activities.SendInput{
		TransferID: req.ID,
		To:         req.To,
		Amount:     req.Amount,
	}).Get(ctx, nil); err != nil {
		return TransferResult{}, err
	}

	return TransferResult{Outcome: OutcomeCompleted}, nil
}
