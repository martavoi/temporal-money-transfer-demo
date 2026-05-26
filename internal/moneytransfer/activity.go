package moneytransfer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"go.temporal.io/sdk/activity"
)

type PayActivities struct {
	URL  string
	HTTP *http.Client
}

func (a *PayActivities) Reserve(ctx context.Context, req TransferRequest) error {
	body := map[string]any{"id": req.ID, "amount": req.Amount}
	return postJSON(ctx, a.HTTP, a.URL+"/reserve", body)
}

func (a *PayActivities) Confirm(ctx context.Context, req TransferRequest) error {
	body := map[string]any{"id": req.ID}
	return postJSON(ctx, a.HTTP, a.URL+"/confirm", body)
}

func (a *PayActivities) Release(ctx context.Context, req TransferRequest) error {
	body := map[string]any{"id": req.ID}
	return postJSON(ctx, a.HTTP, a.URL+"/release", body)
}

type SMSActivities struct {
	URL  string
	HTTP *http.Client
}

func (a *SMSActivities) Send(ctx context.Context, req TransferRequest) error {
	body := map[string]any{
		"to":      req.To,
		"message": fmt.Sprintf("transfer %s of $%d to %s completed", req.ID, req.Amount, req.To),
	}
	return postJSON(ctx, a.HTTP, a.URL+"/sms", body)
}

func Escalate(ctx context.Context, id string) error {
	activity.GetLogger(ctx).Warn("compliance approval pending — escalating", "transfer_id", id)
	return nil
}

func postJSON(ctx context.Context, c *http.Client, url string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("POST %s: %s: %s", url, resp.Status, string(msg))
}
