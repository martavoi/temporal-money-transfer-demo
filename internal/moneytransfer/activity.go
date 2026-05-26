package moneytransfer

import (
	"context"
	"net/http"
)

type PayActivities struct {
	URL  string
	HTTP *http.Client
}

func (a *PayActivities) Reserve(ctx context.Context, req TransferRequest) error { return nil }
func (a *PayActivities) Confirm(ctx context.Context, req TransferRequest) error { return nil }
func (a *PayActivities) Release(ctx context.Context, req TransferRequest) error { return nil }

type SMSActivities struct {
	URL  string
	HTTP *http.Client
}

func (a *SMSActivities) Send(ctx context.Context, req TransferRequest) error { return nil }

func Escalate(ctx context.Context, id string) error { return nil }
