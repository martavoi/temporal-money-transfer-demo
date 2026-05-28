package moneytransfer

const (
	ComplianceSignal = "compliance-decision"
	CancelSignal     = "cancel-request"
)

// Decision is the payload of the compliance signal.
type Decision string

const (
	Approved Decision = "approve"
	Rejected Decision = "reject"
)

// Phase is the externally-queryable workflow stage. Terminal business state is
// not modelled here — it is surfaced via the workflow's TransferResult.
type Phase string

const (
	PhaseReserving          Phase = "Reserving"
	PhaseHoldWindow         Phase = "HoldWindow"
	PhaseAwaitingCompliance Phase = "AwaitingCompliance"
	PhaseConfirming         Phase = "Confirming"
	PhaseDepositing         Phase = "Depositing"
	PhaseNotifying          Phase = "Notifying"
	PhaseCompensating       Phase = "Compensating"
)
