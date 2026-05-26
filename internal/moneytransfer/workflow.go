package moneytransfer

import (
	"errors"
	"time"

	"go.temporal.io/sdk/workflow"
)

const MoneyTransferQueue = "money-transfer"

func defaultActivityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Second,
		// RetryPolicy: &temporal.RetryPolicy{
		//     InitialInterval:    time.Second,
		//     BackoffCoefficient: 2.0,
		//     MaximumInterval:    10 * time.Second,
		//     MaximumAttempts:    0,
		// },
	}
}

func MoneyTransfer(ctx workflow.Context, req TransferRequest) (err error) {
	ctx = workflow.WithActivityOptions(ctx, defaultActivityOptions())
	log := workflow.GetLogger(ctx)

	phase := "Reserving"
	if qerr := workflow.SetQueryHandler(ctx, "phase", func() (string, error) { return phase, nil }); qerr != nil {
		return qerr
	}

	var p *PayActivities
	var s *SMSActivities

	if err = workflow.ExecuteActivity(ctx, p.Reserve, req).Get(ctx, nil); err != nil {
		phase = "Failed"
		return err
	}

	defer func() {
		if err != nil {
			phase = "Compensating"
			dctx, _ := workflow.NewDisconnectedContext(ctx)
			cerr := workflow.ExecuteActivity(dctx, p.Release, req).Get(dctx, nil)
			err = errors.Join(err, cerr)
			phase = "Failed"
		}
	}()

	if req.Amount > req.ComplianceThreshold {
		phase = "AwaitingCompliance"
		decision, derr := awaitCompliance(ctx, req)
		if derr != nil {
			return derr
		}
		if decision == Rejected {
			log.Info("transfer rejected by compliance", "id", req.ID)
			return ErrRejected
		}
	}

	phase = "Confirming"
	if err = workflow.ExecuteActivity(ctx, p.Confirm, req).Get(ctx, nil); err != nil {
		return err
	}

	phase = "Notifying"
	if err = workflow.ExecuteActivity(ctx, s.Send, req).Get(ctx, nil); err != nil {
		return err
	}

	phase = "Completed"
	return nil
}

func awaitCompliance(ctx workflow.Context, req TransferRequest) (Decision, error) {
	ch := workflow.GetSignalChannel(ctx, ComplianceSignal)
	for {
		var decision Decision
		var got bool

		sel := workflow.NewSelector(ctx)
		sel.AddReceive(ch, func(c workflow.ReceiveChannel, _ bool) {
			c.Receive(ctx, &decision)
			got = true
		})
		sel.AddFuture(workflow.NewTimer(ctx, req.EscalateAfter), func(workflow.Future) {})

		sel.Select(ctx)
		if got {
			return decision, nil
		}
		if err := workflow.ExecuteActivity(ctx, Escalate, req.ID).Get(ctx, nil); err != nil {
			return "", err
		}
	}
}
