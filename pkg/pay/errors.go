package pay

import "fmt"

// APIError is returned when the pay service responds with a non-2xx status
// that the client cannot classify as a known domain failure.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("pay API %d: %s", e.StatusCode, e.Body)
}

// ErrInsufficientFunds means the sender does not have enough balance to
// cover the reservation. Permanent at the business level.
type ErrInsufficientFunds struct {
	Cause *APIError
}

func (e *ErrInsufficientFunds) Error() string { return e.Cause.Error() }
func (e *ErrInsufficientFunds) Unwrap() error { return e.Cause }

// ErrInvalidState means the request is rejected for a reason that will not
// resolve by retrying: unknown account, conflicting state, malformed input.
// Permanent at the business level.
type ErrInvalidState struct {
	Cause *APIError
}

func (e *ErrInvalidState) Error() string { return e.Cause.Error() }
func (e *ErrInvalidState) Unwrap() error { return e.Cause }
