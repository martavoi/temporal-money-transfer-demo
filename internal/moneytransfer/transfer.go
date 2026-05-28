package moneytransfer

import "time"

type TransferRequest struct {
	ID                  string        `json:"id"`
	From                string        `json:"from"`
	To                  string        `json:"to"`
	Amount              int64         `json:"amount"`
	ComplianceThreshold int64         `json:"compliance_threshold"`
	HoldWindow          time.Duration `json:"hold_window"`
}

// Outcome is the terminal business result of a money transfer. Every value
// here represents a successfully executed workflow (status COMPLETED); a
// non-nil workflow error is reserved for genuinely unexpected conditions.
type Outcome string

const (
	OutcomeCompleted         Outcome = "Completed"
	OutcomeCancelled         Outcome = "Cancelled"
	OutcomeRejected          Outcome = "Rejected"
	OutcomeInsufficientFunds Outcome = "InsufficientFunds"
	OutcomeInvalidTransfer   Outcome = "InvalidTransfer"
)

// TransferResult is the workflow return value.
type TransferResult struct {
	Outcome Outcome `json:"outcome"`
	Reason  string  `json:"reason,omitempty"`
}
