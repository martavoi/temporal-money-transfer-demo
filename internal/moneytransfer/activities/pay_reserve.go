package activities

import (
	"context"
	"errors"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/temporal"
)

// ReserveInput is the workflow → activity payload for reserving funds.
type ReserveInput struct {
	TransferID string `json:"id"`
	From       string `json:"from"`
	Amount     int64  `json:"amount"`
}

type ReserveOutput struct{}

func (p *Pay) Reserve(ctx context.Context, in ReserveInput) (ReserveOutput, error) {
	err := p.Client.Reserve(ctx, pay.ReserveRequest{
		TrackingRef: p.trackingRef(ctx),
		TransferID:  in.TransferID,
		From:        in.From,
		Amount:      in.Amount,
	})
	switch {
	case err == nil:
		return ReserveOutput{}, nil
	case errors.As(err, new(*pay.ErrInsufficientFunds)):
		return ReserveOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInsufficientFunds, err,
		)
	case errors.As(err, new(*pay.ErrInvalidState)):
		return ReserveOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInvalidTransfer, err,
		)
	default:
		return ReserveOutput{}, err
	}
}
