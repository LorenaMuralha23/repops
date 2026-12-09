package exec

import (
	"context"

	"github.com/LorenaMuralha23/repops/internal/core/plan"
)

// ProcessOne processes one repository on an entry the caller keeps, to observe
// what is already written on it when a step does not return.
func ProcessOne(ctx context.Context, op plan.Operation, entry *Entry, cfg Config) {
	b := &batch{ctx: ctx, op: op, cfg: cfg, access: cfg.Session.Access}
	b.process(entry.Repo, entry)
}

// RunHandoff runs a hand-off that plan.Preview.Confirm cannot produce, for the
// AC-21 refusals.
func RunHandoff(ctx context.Context, op plan.Operation, items []plan.Item, cfg Config) Report {
	return run(ctx, handoff{op: op, items: items}, cfg)
}
