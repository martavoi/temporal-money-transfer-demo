package activities

import (
	"context"
	"errors"

	"github.com/martavoi/temporal-money-transfer-demo/pkg/pay"
	"go.temporal.io/sdk/temporal"
)

// DepositInput is the workflow → activity payload for crediting the recipient.
type DepositInput struct {
	TransferID string `json:"id"`
	To         string `json:"to"`
	Amount     int64  `json:"amount"`
}

type DepositOutput struct{}

func (p *Pay) Deposit(ctx context.Context, in DepositInput) (DepositOutput, error) {
	err := p.Client.Deposit(ctx, pay.DepositRequest{
		TrackingRef: p.trackingRef(ctx),
		TransferID:  in.TransferID,
		To:          in.To,
		Amount:      in.Amount,
	})
	switch {
	case err == nil:
		return DepositOutput{}, nil
	case errors.As(err, new(*pay.ErrInvalidState)):
		return DepositOutput{}, temporal.NewNonRetryableApplicationError(
			err.Error(), FailureInvalidTransfer, err,
		)
	default:
		return DepositOutput{}, err
	}
}
