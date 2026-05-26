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
	"go.temporal.io/sdk/client"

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
}

type decisionReq struct {
	Decision moneytransfer.Decision `json:"decision"`
}

func main() {
	addr := envOr("API_ADDR", ":8080")
	temporalHost := envOr("TEMPORAL_HOST", "temporal:7233")
	namespace := envOr("TEMPORAL_NAMESPACE", "default")

	threshold, err := strconv.ParseInt(envOr("COMPLIANCE_THRESHOLD", "1000"), 10, 64)
	if err != nil {
		log.Fatalf("COMPLIANCE_THRESHOLD: %v", err)
	}
	escalateAfter, err := time.ParseDuration(envOr("ESCALATE_AFTER", "2m"))
	if err != nil {
		log.Fatalf("ESCALATE_AFTER: %v", err)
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
			EscalateAfter:       escalateAfter,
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
		if qv, qerr := c.QueryWorkflow(r.Context(), id, "", "phase"); qerr == nil {
			var phase string
			if err := qv.Get(&phase); err == nil {
				resp.Phase = phase
			}
		}
		writeJSON(w, http.StatusOK, resp)
	})

	log.Printf("api listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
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
