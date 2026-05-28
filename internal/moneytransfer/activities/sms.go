package activities

import (
	"context"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/sms"
	"go.temporal.io/sdk/activity"
)

// SMS holds dependencies shared by SMS activities.
type SMS struct {
	Client sms.Client
}

func (s *SMS) trackingRef(ctx context.Context) string {
	info := activity.GetInfo(ctx)
	return info.WorkflowExecution.RunID + "-" + info.ActivityID
}
