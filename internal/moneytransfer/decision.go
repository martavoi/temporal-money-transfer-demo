package moneytransfer

import "errors"

const ComplianceSignal = "compliance-decision"

type Decision string

const (
	Approved Decision = "approve"
	Rejected Decision = "reject"
)

var ErrRejected = errors.New("transfer rejected by compliance")
