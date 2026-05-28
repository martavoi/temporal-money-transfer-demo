package pay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// ReserveRequest is the payload for reserving funds from the sender.
type ReserveRequest struct {
	TrackingRef string
	TransferID  string
	From        string
	Amount      int64
}

// ConfirmRequest is the payload for confirming a reservation.
type ConfirmRequest struct {
	TrackingRef string
	TransferID  string
	From        string
}

// DepositRequest is the payload for crediting the recipient.
type DepositRequest struct {
	TrackingRef string
	TransferID  string
	To          string
	Amount      int64
}

// ReleaseRequest is the payload for releasing a reservation (compensation).
type ReleaseRequest struct {
	TrackingRef string
	TransferID  string
	From        string
	Amount      int64
}

// RefundRequest is the payload for refunding after a failed deposit.
type RefundRequest struct {
	TrackingRef string
	TransferID  string
	From        string
	Amount      int64
}

// Client talks to the pay service API.
//
// Methods return one of:
//   - nil on success
//   - *ErrInsufficientFunds / *ErrInvalidState for permanent business failures
//   - *APIError for non-2xx responses the client cannot classify (treat as transient)
//   - any other error (network, decode, ...) for transient failures
type Client interface {
	Reserve(ctx context.Context, req ReserveRequest) error
	Confirm(ctx context.Context, req ConfirmRequest) error
	Deposit(ctx context.Context, req DepositRequest) error
	Release(ctx context.Context, req ReleaseRequest) error
	Refund(ctx context.Context, req RefundRequest) error
}

type httpClient struct {
	baseURL string
	http    *http.Client
}

// NewHTTPClient returns a Client that POSTs JSON to the pay service at baseURL.
func NewHTTPClient(baseURL string, c *http.Client) Client {
	return &httpClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    c,
	}
}

func (c *httpClient) Reserve(ctx context.Context, req ReserveRequest) error {
	err := c.postJSON(ctx, c.baseURL+"/reserve", reserveBody{
		TrackingRef: req.TrackingRef,
		ID:          req.TransferID,
		From:        req.From,
		Amount:      req.Amount,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.StatusCode == http.StatusBadRequest && strings.Contains(apiErr.Body, "insufficient funds") {
		return &ErrInsufficientFunds{Cause: apiErr}
	}
	if isInvalidStateStatus(apiErr.StatusCode) {
		return &ErrInvalidState{Cause: apiErr}
	}
	return apiErr
}

func (c *httpClient) Confirm(ctx context.Context, req ConfirmRequest) error {
	err := c.postJSON(ctx, c.baseURL+"/confirm", confirmBody{
		TrackingRef: req.TrackingRef,
		ID:          req.TransferID,
		From:        req.From,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if isInvalidStateStatus(apiErr.StatusCode) {
		return &ErrInvalidState{Cause: apiErr}
	}
	return apiErr
}

func (c *httpClient) Deposit(ctx context.Context, req DepositRequest) error {
	err := c.postJSON(ctx, c.baseURL+"/deposit", depositBody{
		TrackingRef: req.TrackingRef,
		ID:          req.TransferID,
		To:          req.To,
		Amount:      req.Amount,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if isInvalidStateStatus(apiErr.StatusCode) {
		return &ErrInvalidState{Cause: apiErr}
	}
	return apiErr
}

func (c *httpClient) Release(ctx context.Context, req ReleaseRequest) error {
	err := c.postJSON(ctx, c.baseURL+"/release", releaseBody{
		TrackingRef: req.TrackingRef,
		ID:          req.TransferID,
		From:        req.From,
		Amount:      req.Amount,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.StatusCode == http.StatusConflict {
		return &ErrInvalidState{Cause: apiErr}
	}
	return apiErr
}

func (c *httpClient) Refund(ctx context.Context, req RefundRequest) error {
	err := c.postJSON(ctx, c.baseURL+"/refund", refundBody{
		TrackingRef: req.TrackingRef,
		ID:          req.TransferID,
		From:        req.From,
		Amount:      req.Amount,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	if apiErr.StatusCode == http.StatusConflict {
		return &ErrInvalidState{Cause: apiErr}
	}
	return apiErr
}

// isInvalidStateStatus returns true for status codes that signal a permanent
// business rejection (bad input, missing resource, state conflict).
func isInvalidStateStatus(code int) bool {
	return code == http.StatusBadRequest ||
		code == http.StatusNotFound ||
		code == http.StatusConflict
}

type reserveBody struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
	Amount      int64  `json:"amount"`
}

type confirmBody struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
}

type depositBody struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	To          string `json:"to"`
	Amount      int64  `json:"amount"`
}

type releaseBody struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
	Amount      int64  `json:"amount"`
}

type refundBody struct {
	TrackingRef string `json:"tracking_ref"`
	ID          string `json:"id"`
	From        string `json:"from"`
	Amount      int64  `json:"amount"`
}

func (c *httpClient) postJSON(ctx context.Context, url string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg, _ := io.ReadAll(resp.Body)
	return &APIError{StatusCode: resp.StatusCode, Body: string(msg)}
}
