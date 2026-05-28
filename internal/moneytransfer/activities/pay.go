package activities

import (
	"context"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/activity"
)

// Pay holds dependencies shared by payment activities.
type Pay struct {
	Client pay.Client
}

func (p *Pay) trackingRef(ctx context.Context) string {
	info := activity.GetInfo(ctx)
	return info.WorkflowExecution.RunID + "-" + info.ActivityID
}
