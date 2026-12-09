package exec

import (
	"context"

	"github.com/LorenaMuralha23/repops/internal/core/plan"
)

// RunHandoff runs a hand-off that plan.Preview.Confirm cannot produce, for the
// AC-21 refusals.
func RunHandoff(ctx context.Context, op plan.Operation, items []plan.Item, cfg Config) Report {
	return run(ctx, handoff{op: op, items: items}, cfg)
}
