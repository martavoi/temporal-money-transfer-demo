package activities

import (
	"context"
	"fmt"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/sms"
)

// SendInput is the workflow → activity payload for the completion SMS.
type SendInput struct {
	TransferID string `json:"transfer_id"`
	To         string `json:"to"`
	Amount     int64  `json:"amount"`
}

type SendOutput struct{}

func (s *SMS) Send(ctx context.Context, in SendInput) (SendOutput, error) {
	err := s.Client.Send(ctx, sms.SendRequest{
		TrackingRef: s.trackingRef(ctx),
		To:          in.To,
		Message: fmt.Sprintf(
			"transfer %s of $%d to %s completed",
			in.TransferID, in.Amount, in.To,
		),
	})
	return SendOutput{}, err
}
