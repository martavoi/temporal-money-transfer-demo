package activities

import (
	"context"
	"errors"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/temporal"
)

// RefundInput is the workflow → activity payload for refunding after a failed deposit.
type RefundInput struct {
	TransferID string `json:"id"`
	From       string `json:"from"`
	Amount     int64  `json:"amount"`
}

type RefundOutput struct{}

func (p *Pay) Refund(ctx context.Context, in RefundInput) (RefundOutput, error) {
	err := p.Client.Refund(ctx, pay.RefundRequest{
		TrackingRef: p.trackingRef(ctx),
		TransferID:  in.TransferID,
		From:        in.From,
		Amount:      in.Amount,
	})
	switch {
	case err == nil:
		return RefundOutput{}, nil
	case errors.As(err, new(*pay.ErrInvalidState)):
		return RefundOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInvalidTransfer, err,
		)
	default:
		return RefundOutput{}, err
	}
}
