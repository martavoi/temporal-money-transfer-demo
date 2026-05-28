package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"

	"github.com/martavoi/temporal-money-transfer-demo/internal/moneytransfer"
)

type startReq struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int64  `json:"amount"`
}

type startResp struct {
	TransferID string `json:"transfer_id"`
}

type statusResp struct {
	TransferID string `json:"transfer_id"`
	Status     string `json:"status"`
	Phase      string `json:"phase,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

func main() {
	addr := envOr("API_ADDR", ":8080")
	temporalHost := envOr("TEMPORAL_HOST", "temporal:7233")
	namespace := envOr("TEMPORAL_NAMESPACE", "default")

	threshold, err := strconv.ParseInt(envOr("COMPLIANCE_THRESHOLD", "1000"), 10, 64)
	if err != nil {
		log.Fatalf("COMPLIANCE_THRESHOLD: %v", err)
	}
	holdWindow, err := time.ParseDuration(envOr("HOLD_WINDOW", "5m"))
	if err != nil {
		log.Fatalf("HOLD_WINDOW: %v", err)
	}

	c, err := client.Dial(client.Options{HostPort: temporalHost, Namespace: namespace})
	if err != nil {
		log.Fatalf("dial temporal: %v", err)
	}
	defer c.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("POST /transfers", func(w http.ResponseWriter, r *http.Request) {
		var body startReq
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpError(w, http.StatusBadRequest, "invalid json")
			return
		}
		if body.From == "" || body.To == "" || body.From == body.To || body.Amount <= 0 {
			httpError(w, http.StatusBadRequest, "invalid transfer fields")
			return
		}

		req := moneytransfer.TransferRequest{
			ID:                  "tr-" + uuid.NewString(),
			From:                body.From,
			To:                  body.To,
			Amount:              body.Amount,
			ComplianceThreshold: threshold,
			HoldWindow:          holdWindow,
		}
		opts := client.StartWorkflowOptions{ID: req.ID, TaskQueue: moneytransfer.MoneyTransferQueue}
		if _, err := c.ExecuteWorkflow(r.Context(), opts, moneytransfer.MoneyTransfer, req); err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, startResp{TransferID: req.ID})
	})

	mux.HandleFunc("POST /transfers/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		signalDecision(c, w, r, moneytransfer.Approved)
	})

	mux.HandleFunc("POST /transfers/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		signalDecision(c, w, r, moneytransfer.Rejected)
	})

	mux.HandleFunc("POST /transfers/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := c.SignalWorkflow(r.Context(), id, "", moneytransfer.CancelSignal, nil); err != nil {
			if errors.Is(err, context.Canceled) {
				httpError(w, http.StatusRequestTimeout, err.Error())
				return
			}
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /transfers/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		desc, err := c.DescribeWorkflowExecution(r.Context(), id, "")
		if err != nil {
			httpError(w, http.StatusNotFound, err.Error())
			return
		}
		resp := statusResp{
			TransferID: id,
			Status:     desc.WorkflowExecutionInfo.Status.String(),
		}
		switch desc.WorkflowExecutionInfo.Status {
		case enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING:
			if qv, qerr := c.QueryWorkflow(r.Context(), id, "", "phase"); qerr == nil {
				var phase string
				if err := qv.Get(&phase); err == nil {
					resp.Phase = phase
				}
			}
		case enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED:
			var result moneytransfer.TransferResult
			if err := c.GetWorkflow(r.Context(), id, "").Get(r.Context(), &result); err == nil {
				resp.Outcome = string(result.Outcome)
				resp.Reason = result.Reason
			}
		case enumspb.WORKFLOW_EXECUTION_STATUS_FAILED:
			if reason := workflowFailureReason(r.Context(), c, id); reason != "" {
				resp.Reason = reason
			}
		}
		writeJSON(w, http.StatusOK, resp)
	})

	log.Printf("api listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func workflowFailureReason(ctx context.Context, c client.Client, id string) string {
	run := c.GetWorkflow(ctx, id, "")
	err := run.Get(ctx, nil)
	if err == nil {
		return ""
	}
	return applicationErrorType(err)
}

func applicationErrorType(err error) string {
	var appErr *temporal.ApplicationError
	if errors.As(err, &appErr) {
		return appErr.Type()
	}
	return ""
}

func signalDecision(c client.Client, w http.ResponseWriter, r *http.Request, d moneytransfer.Decision) {
	id := r.PathValue("id")
	if err := c.SignalWorkflow(r.Context(), id, "", moneytransfer.ComplianceSignal, d); err != nil {
		if errors.Is(err, context.Canceled) {
			httpError(w, http.StatusRequestTimeout, err.Error())
			return
		}
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
