package exec

import (
	"context"
	"errors"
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
	// (ADR-0005 item 7). The pre-execution refresh has its own, in auth.
	completionTimeout = 30 * time.Second
)

// Config is what an execution needs besides the confirmed set.
type Config struct {
	Operation Operation
	// Copier is required for a deletion with copy and unused otherwise.
	Copier ports.LocalCopier
	// Gateway is used only for the pre-execution refresh and the read-only 403
	// probe (GET /user).
	Gateway ports.GitHubGateway
	// Store is read once before the first repository (UC-06 §4.2).
	Store ports.CredentialStore
	// Session is the connection the run is using: the guard's, or the one of
	// the delete-permission upgrade. The requests use the access token that the
	// pre-execution check returns for it.
	Session auth.Session
	// EarlierAccess is the access token that an upgrade replaced, or empty. It
	// is only redacted.
	EarlierAccess ports.Secret
	Observer      Observer
	// OnCredentials, if set, is called on the executing goroutine with the
	// credential values of the run as soon as they are known: first the session
	// and earlier tokens, then, after the pre-execution check, the complete set
	// with the renewed pair. It lets the caller redact what it writes during the
	// run (the progress lines) with the same values as the report.
	OnCredentials func([]ports.Secret)
}

// handoff is a confirmed set as plain values. Execute is its only production
// source, from a plan.Confirmed; it exists so the refusals that Confirm cannot
// produce can be tested.
type handoff struct {
	op    plan.Operation
	items []plan.Item
}

// Execute processes the confirmed set, and nothing else, and returns the
// report (BR-17). A hand-off it cannot trust is refused before any request or
// credential read: every eligible repository is "not executed" with "internal
// error".
//
// ctx is the interrupt (S-10): once it is done no repository starts and no
// change request that was not already sent is sent. A panic on this goroutine
// does not leave Execute; the report built so far is returned, with
// InternalError set.
func Execute(ctx context.Context, c plan.Confirmed, cfg Config) Report {
	return run(ctx, handoff{op: c.Operation(), items: c.Items()}, cfg)
}

// batch is the state of one execution.
type batch struct {
	ctx context.Context
	op  plan.Operation
	cfg Config
	// access is the token the pre-execution check returned; empty before it.
	access ports.Secret
	// lastChange is when the latest change request returned; zero before the
	// first one.
	lastChange time.Time
	inFlight   bool
}

// run keeps the report in its named result, so that the recover below returns
// everything recorded before a panic (UC-06 §4.9, ADR-0008 item 3).
func run(ctx context.Context, h handoff, cfg Config) (report Report) {
	// started is the index of the repository in progress, from just before its
	// first revalidation until its entry is recorded; -1 when there is none.
	started := -1
	defer func() {
		// The panic value is discarded: it is never shown or kept.
		if recover() != nil {
			report.crashed(started)
		}
	}()

	// Every entry starts as "not done"; only what follows changes that.
	report.Entries = make([]Entry, len(h.items))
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
	b.prepare(&report)

	position := 0
	cutShort := false
	for i, item := range h.items {
		if !item.Eligible() {
			continue
		}
		position++
		entry := &report.Entries[i]
		// The spacing wait comes before the revalidation, so the repository is
		// not started yet. With a copy it comes after it, before the final reads.
		if !b.halted(&report.Stop) && !b.withCopy() {
			b.waitSpacing()
		}
		if !b.halted(&report.Stop) && cfg.Observer.Starting(position, total, item.Repo) != nil {
			report.Stop = Stop{Reason: ReasonOutputFailed}
		}
		// Checked again: an interrupt may have arrived during the wait or the
		// progress line.
		if b.halted(&report.Stop) {
			entry.Reason, entry.Retry = report.Stop.Reason, report.Stop.Retry
			cfg.Observer.Recorded(position)
			continue
		}

		started = i
		v := b.process(item.Repo, entry)
		entry.Outcome, entry.Reason, entry.Detail, entry.Retry = v.outcome, v.reason, v.detail, v.retry
		report.Stop = v.stop
		started = -1
		if v.reason == ReasonInterrupted || v.detail.Phrase == PhraseInterrupted {
			cutShort = true
		}
		if b.inFlight {
			b.inFlight = false
			cfg.Observer.ChangeInFlight(false)
		}
		cfg.Observer.Recorded(position)
	}
	// An interrupt that only cut the last repository short still stopped the run.
	if report.Stop.Reason == "" && cutShort && b.interrupted() {
		report.Stop = Stop{Reason: ReasonInterrupted}
	}
	return report
}

// prepare runs the pre-execution credential check (UC-06 §4.2). A failure
// becomes the stop of the batch, so that no repository starts. After an
// interrupt nothing is set here: halted finds it, with its precedence.
func (b *batch) prepare(report *Report) {
	// Known even if the check does not return.
	report.Credentials = []ports.Secret{b.cfg.Session.Access, b.cfg.EarlierAccess}
	b.credentialsKnown(report.Credentials)
	session, credentials, err := auth.PreExecution(b.ctx, b.cfg.Store, b.cfg.Gateway,
		b.cfg.Session, b.cfg.EarlierAccess)
	report.Credentials = credentials
	b.credentialsKnown(credentials)

	var (
		unreadable *auth.CredentialReadError
		notSaved   *auth.RefreshSaveError
	)
	switch {
	case err == nil:
		b.access = session.Access
	case errors.As(err, &unreadable):
		report.Stop.Reason = ReasonCredentialUnreadable
	case errors.Is(err, auth.ErrCredentialChanged):
		report.Stop.Reason = ReasonCredentialChanged
	case errors.As(err, &notSaved):
		report.Stop.Reason = ReasonCredentialNotSaved
	case errors.Is(err, ports.ErrRejected):
		report.Stop.Reason = ReasonCredentialRejected
	case errors.Is(err, auth.ErrInterrupted) && b.interrupted():
	default:
		report.Stop.Reason, report.InternalError = ReasonInternalError, true
	}
}

// halted reports that no further repository may start, and records why in stop.
// A reason already there (a batch stop or a §4.2 failure) wins over an output
// failure, which wins over an interrupt (S-11, S-14).
func (b *batch) halted(stop *Stop) bool {
	switch {
	case stop.Reason != "":
	case b.cfg.Observer.OutputFailed():
		stop.Reason = ReasonOutputFailed
	case b.interrupted():
		stop.Reason = ReasonInterrupted
	default:
		return false
	}
	return true
}

func (b *batch) credentialsKnown(c []ports.Secret) {
	if b.cfg.OnCredentials != nil {
		b.cfg.OnCredentials(c)
	}
}

func (b *batch) interrupted() bool { return b.ctx.Err() != nil }

// crashed completes the report after a panic. The repository in progress, if
// any, is "unknown": its change request may have been sent. It keeps the paths
// already written on it. Recorded entries do not change, and the others are
// still "not executed" with "internal error", as they started out.
func (r *Report) crashed(started int) {
	r.InternalError = true
	if started >= 0 {
		e := &r.Entries[started]
		e.Outcome, e.Reason = status.Unknown, ReasonVerify
		e.Detail, e.Retry = Detail{Phrase: PhraseInternalError}, Retry{}
	}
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
	if cfg.Operation == nil || cfg.Gateway == nil || cfg.Store == nil || cfg.Observer == nil ||
		cfg.Operation.Kind() != h.op {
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
// S-16), with no interrupt seen after any of them. Between the last
// revalidation and the change request nothing waits or does I/O.
//
// A step that was interrupted gives its own verdict; the checks here are for a
// step that completed anyway (D-054 OQ-4).
func (b *batch) process(r model.RepoSnapshot, entry *Entry) verdict {
	if v, proceed := b.revalidate(r); !proceed {
		return v
	}
	// The confirmed operation alone says whether a copy is required.
	if b.withCopy() {
		if b.interrupted() {
			return interrupted()
		}
		if v, proceed := b.copyRepository(r, entry); !proceed {
			return v
		}
		// False also when the interrupt arrived during the copy.
		if !b.waitSpacing() {
			return interrupted()
		}
		if v, proceed := b.checkReferences(r, entry.CopyPath); !proceed {
			return v
		}
		if b.interrupted() {
			return interrupted()
		}
		if v, proceed := b.revalidate(r); !proceed {
			return v
		}
	}
	b.inFlight = true
	b.cfg.Observer.ChangeInFlight(true)
	// The last check. From here on an interrupt cancels nothing.
	if b.interrupted() {
		return interrupted()
	}
	return b.change(r)
}

func (b *batch) withCopy() bool { return b.op.Kind() == plan.KindDeleteWithCopy }

// waitSpacing waits until the next change request may be prepared, or until an
// interrupt. It returns false after an interrupt, whether it had to wait or not.
func (b *batch) waitSpacing() bool {
	if !b.lastChange.IsZero() {
		timer := time.NewTimer(time.Until(b.lastChange.Add(changeSpacing)))
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-b.ctx.Done():
		}
	}
	return !b.interrupted()
}

// scopes are the permissions the operation needs (ADR-0005 item 4a row 4).
func (b *batch) scopes() []string {
	if b.op.Kind() == plan.KindChangeVisibility {
		return []string{auth.ScopeRepo}
	}
	return []string{auth.ScopeRepo, auth.ScopeDeleteRepo}
}
