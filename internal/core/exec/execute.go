package exec

import (
	"context"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
)

const (
	// changeSpacing is the least time between the return of a change request
	// and the next one (ADR-0005 item 6).
	changeSpacing = time.Second
	// completionTimeout bounds each request that no interrupt may cancel
	// (ADR-0005 item 7).
	completionTimeout = 30 * time.Second
)

// Config is what an execution needs besides the confirmed set.
type Config struct {
	Operation Operation
	// Copier is required for a deletion with copy and unused otherwise.
	Copier ports.LocalCopier
	// Gateway is used only for the read-only 403 probe (GET /user).
	Gateway ports.GitHubGateway
	// Access is the access token the run is using.
	Access   ports.Secret
	Observer Observer
}

// handoff is a confirmed set as plain values. Execute is its only production
// source, from a plan.Confirmed; it exists so the refusals that Confirm cannot
// produce can be tested.
type handoff struct {
	op    plan.Operation
	items []plan.Item
}

// Execute processes the confirmed set, and nothing else, and returns the
// report (BR-17). A hand-off it cannot trust is refused before any request:
// every eligible repository is "not executed" with "internal error".
func Execute(ctx context.Context, c plan.Confirmed, cfg Config) Report {
	return run(ctx, handoff{op: c.Operation(), items: c.Items()}, cfg)
}

// batch is the state of one execution.
type batch struct {
	ctx context.Context
	op  plan.Operation
	cfg Config
	// lastChange is when the latest change request returned; zero before the
	// first one.
	lastChange time.Time
	inFlight   bool
}

func run(ctx context.Context, h handoff, cfg Config) Report {
	// Every entry starts as "not done"; only the loop below changes that.
	report := Report{Entries: make([]Entry, len(h.items))}
	total := 0
	for i, item := range h.items {
		e := Entry{Repo: item.Repo, Outcome: status.NotExecuted, Reason: ReasonInternalError}
		if item.Eligible() {
			total++
		} else {
			e.Outcome, e.Reason = status.Skipped, Reason(item.Skip.String())
		}
		report.Entries[i] = e
	}
	if total == 0 || !accepted(h, cfg) {
		report.InternalError = true
		return report
	}

	b := &batch{ctx: ctx, op: h.op, cfg: cfg}
	position := 0
	for i, item := range h.items {
		if !item.Eligible() {
			continue
		}
		position++
		entry := &report.Entries[i]
		if report.Stop.Reason != "" {
			entry.Reason, entry.Retry = report.Stop.Reason, report.Stop.Retry
			cfg.Observer.Recorded(position)
			continue
		}
		// Before the revalidation, so the repository is not started yet. With a
		// copy the wait comes after it, before the final reads.
		if !b.withCopy() {
			b.waitSpacing()
		}
		_ = cfg.Observer.Starting(position, total, item.Repo)

		v := b.process(item.Repo, entry)
		entry.Outcome, entry.Reason, entry.Detail, entry.Retry = v.outcome, v.reason, v.detail, v.retry
		report.Stop = v.stop
		if b.inFlight {
			b.inFlight = false
			cfg.Observer.ChangeInFlight(false)
		}
		cfg.Observer.Recorded(position)
	}
	return report
}

// accepted checks the hand-off (S-1). Only the operations listed here run: an
// unset or unknown one is refused, and so is a deletion with copy that has no
// copier, so that nothing can be deleted without its copy.
func accepted(h handoff, cfg Config) bool {
	switch h.op.Kind() {
	case plan.KindChangeVisibility, plan.KindDelete:
	case plan.KindDeleteWithCopy:
		if cfg.Copier == nil {
			return false
		}
	default:
		return false
	}
	if cfg.Operation == nil || cfg.Gateway == nil || cfg.Observer == nil || cfg.Operation.Kind() != h.op {
		return false
	}
	// The identifiers of every item are checked, so a zero item, which looks
	// eligible, is never acted on.
	seen := make(map[int64]bool, len(h.items))
	for _, item := range h.items {
		id := item.Repo.ID
		if id <= 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// process takes one started repository to its verdict. The change request is
// reached only when every step before it says to proceed: a positive
// revalidation and, for a deletion with copy, a verified copy, matching
// references and a second positive revalidation, in that order (BR-10, BR-17,
// S-16). Between the last revalidation and the change request nothing waits or
// does I/O.
func (b *batch) process(r model.RepoSnapshot, entry *Entry) verdict {
	if v, proceed := b.revalidate(r); !proceed {
		return v
	}
	// The confirmed operation alone says whether a copy is required.
	if b.withCopy() {
		if v, proceed := b.copyRepository(r, entry); !proceed {
			return v
		}
		b.waitSpacing()
		if v, proceed := b.checkReferences(r, entry.CopyPath); !proceed {
			return v
		}
		if v, proceed := b.revalidate(r); !proceed {
			return v
		}
	}
	b.inFlight = true
	b.cfg.Observer.ChangeInFlight(true)
	return b.change(r)
}

func (b *batch) withCopy() bool { return b.op.Kind() == plan.KindDeleteWithCopy }

func (b *batch) waitSpacing() {
	if !b.lastChange.IsZero() {
		time.Sleep(time.Until(b.lastChange.Add(changeSpacing)))
	}
}

// scopes are the permissions the operation needs (ADR-0005 item 4a row 4).
func (b *batch) scopes() []string {
	if b.op.Kind() == plan.KindChangeVisibility {
		return []string{auth.ScopeRepo}
	}
	return []string{auth.ScopeRepo, auth.ScopeDeleteRepo}
}
