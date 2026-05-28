package activities

import (
	"context"
	"errors"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/temporal"
)

// ConfirmInput is the workflow → activity payload for confirming a reservation.
type ConfirmInput struct {
	TransferID string `json:"id"`
	From       string `json:"from"`
}

type ConfirmOutput struct{}

func (p *Pay) Confirm(ctx context.Context, in ConfirmInput) (ConfirmOutput, error) {
	err := p.Client.Confirm(ctx, pay.ConfirmRequest{
		TrackingRef: p.trackingRef(ctx),
		TransferID:  in.TransferID,
		From:        in.From,
	})
	switch {
	case err == nil:
		return ConfirmOutput{}, nil
	case errors.As(err, new(*pay.ErrInvalidState)):
		return ConfirmOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInvalidTransfer, err,
		)
	default:
		return ConfirmOutput{}, err
	}
}
