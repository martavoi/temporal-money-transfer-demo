package activities

import (
	"context"
	"errors"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/temporal"
)

// ReleaseInput is the workflow → activity payload for releasing funds (compensation).
type ReleaseInput struct {
	TransferID string `json:"id"`
	From       string `json:"from"`
	Amount     int64  `json:"amount"`
}

type ReleaseOutput struct{}

func (p *Pay) Release(ctx context.Context, in ReleaseInput) (ReleaseOutput, error) {
	err := p.Client.Release(ctx, pay.ReleaseRequest{
		TrackingRef: p.trackingRef(ctx),
		TransferID:  in.TransferID,
		From:        in.From,
		Amount:      in.Amount,
	})
	switch {
	case err == nil:
		return ReleaseOutput{}, nil
	case errors.As(err, new(*pay.ErrInvalidState)):
		return ReleaseOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInvalidTransfer, err,
		)
	default:
		return ReleaseOutput{}, err
	}
}
