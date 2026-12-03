package main

// outcomeKind classifies a TCP or Modbus operation without losing the
// difference between absence, refusal, timeout and malformed data.
type outcomeKind int

const (
	outcomeOK outcomeKind = iota
	outcomeException
	outcomeGateway
	outcomeBusy
	outcomeUnsupported
	outcomeMalformed
	outcomeMismatch
	outcomeTimeout
	outcomeRefused
	outcomeDisconnected
	outcomeCancelled
	outcomeBudget
	outcomeError
)

func (k outcomeKind) String() string {
	switch k {
	case outcomeOK:
		return "OK"
	case outcomeException:
		return "Modbus exception"
	case outcomeGateway:
		return "gateway exception"
	case outcomeBusy:
		return "server busy"
	case outcomeUnsupported:
		return "unsupported function"
	case outcomeMalformed:
		return "malformed response"
	case outcomeMismatch:
		return "mismatched response"
	case outcomeTimeout:
		return "timeout"
	case outcomeRefused:
		return "connection refused"
	case outcomeDisconnected:
		return "disconnected"
	case outcomeCancelled:
		return "cancelled"
	case outcomeBudget:
		return "request budget exhausted"
	default:
		return "error"
	}
}

// responding reports whether a structurally valid response proves that a
// Modbus server is present. Any valid exception does.
func (k outcomeKind) responding() bool {
	switch k {
	case outcomeOK, outcomeException, outcomeGateway, outcomeBusy, outcomeUnsupported:
		return true
	default:
		return false
	}
}
