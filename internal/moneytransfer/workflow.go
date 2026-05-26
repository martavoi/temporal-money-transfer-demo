package moneytransfer

import (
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

func MoneyTransfer(ctx workflow.Context, req TransferRequest) error {
	ctx = workflow.WithActivityOptions(ctx, defaultActivityOptions())
	_ = ctx
	_ = req
	return nil
}
