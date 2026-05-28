package activities

// Failure type labels stamped on temporal.NonRetryableApplicationError by pay
// activities. The workflow inspects ApplicationError.Type() against these to
// derive a business Outcome.
//
// These are NOT Go errors — they are the activity↔workflow failure protocol.
const (
	FailureInsufficientFunds = "InsufficientFunds"
	FailureInvalidTransfer   = "InvalidTransfer"
)
