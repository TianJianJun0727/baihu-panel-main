package webhook

const (
	Pending     = "pending"
	Queued      = "queued"
	Running     = "running"
	Succeeded   = "succeeded"
	Failed      = "failed"
	TimedOut    = "timed_out"
	Cancelled   = "cancelled"
	Interrupted = "interrupted"
)

func IsTerminal(s string) bool {
	switch s {
	case Succeeded, Failed, TimedOut, Cancelled, Interrupted:
		return true
	}
	return false
}
func ResultStatus(s string) string {
	switch s {
	case "success":
		return Succeeded
	case "timeout":
		return TimedOut
	case "cancelled":
		return Cancelled
	default:
		return Failed
	}
}

// RecoverStatus is deliberately conservative: uncertain side effects are never retried.
func RecoverStatus(s string) string {
	switch s {
	case Queued:
		return Pending
	case Running:
		return Interrupted
	default:
		return s
	}
}
