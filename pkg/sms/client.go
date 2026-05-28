package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// SendRequest is the payload for sending an SMS.
type SendRequest struct {
	TrackingRef string
	To          string
	Message     string
}

// Client talks to the SMS service API.
type Client interface {
	Send(ctx context.Context, req SendRequest) error
}

type httpClient struct {
	baseURL string
	http    *http.Client
}

// NewHTTPClient returns a Client that POSTs JSON to the SMS service at baseURL.
func NewHTTPClient(baseURL string, c *http.Client) Client {
	return &httpClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    c,
	}
}

func (c *httpClient) Send(ctx context.Context, req SendRequest) error {
	return c.postJSON(ctx, c.baseURL+"/sms", sendBody{
		TrackingRef: req.TrackingRef,
		To:          req.To,
		Message:     req.Message,
	})
}

type sendBody struct {
	TrackingRef string `json:"tracking_ref"`
	To          string `json:"to"`
	Message     string `json:"message"`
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
	return fmt.Errorf("POST %s: %s: %s", url, resp.Status, string(msg))
}
