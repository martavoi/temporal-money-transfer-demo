package moneytransfer

import "time"

type TransferRequest struct {
	ID                  string        `json:"id"`
	From                string        `json:"from"`
	To                  string        `json:"to"`
	Amount              int64         `json:"amount"`
	ComplianceThreshold int64         `json:"compliance_threshold"`
	EscalateAfter       time.Duration `json:"escalate_after"`
}
