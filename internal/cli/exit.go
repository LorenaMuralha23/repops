package cli

// Exit status codes (NFR-05, ADR-0008 item 1). cmd/repops is the only caller of
// os.Exit; everything in this package returns one of these values.
const (
	// ExitSuccess: every outcome succeeded or was skipped, or nothing to do.
	ExitSuccess = 0
	// ExitFailure: could not start, or no success and at least one failure.
	ExitFailure = 1
	// ExitUsage: invalid invocation, detected before anything else starts.
	ExitUsage = 2
	// ExitPartial: at least one success and at least one failure. Batch
	// operations only (UC-06): the exit status of runBatch.
	ExitPartial = 3
	// ExitCancelled: cancelled before any repository was processed.
	ExitCancelled = 4
)
