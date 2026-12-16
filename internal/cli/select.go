package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/listing"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/selection"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Messages of "repops select" (UC-03 spec §6, plan §4). Kept together for
// the AC-23 review. Guard and listing messages are UC-01's and UC-02's,
// unchanged (access.go, list.go). The view's own copy is in selectrender.go.
const (
	msgSelectNeedsTerminal = "this command needs an interactive terminal: standard input and standard " +
		"output must both be a terminal. RepOps has no non-interactive mode."
	msgSelectWhereToRun   = "Run it in Windows Terminal, PowerShell, cmd or another terminal."
	msgSelectCancelled    = "Selection cancelled; nothing was changed."
	msgSelectNotStarted   = "Interrupted before the selection started; nothing was selected or changed."
	msgSelectTerminalFail = "the terminal could not be read or written, so the selection was stopped; " +
		"nothing was selected or changed."
	msgSelectTerminalTodo = "Run the command again in an interactive terminal."
	// msgUpgradeInterrupted is the S-3 cancel of "repops delete": the interrupt came
	// after the delete permission was stored (UC-05 spec §6).
	msgUpgradeInterrupted = "cancelled; the delete permission was granted and stored; no repository or folder " +
		"was changed; revoke it at https://github.com/settings/applications if you do not want to keep it"
	msgSelectedOne  = "1 repository selected"
	msgSelectedMany = "%d repositories selected"
)

// selected is what the selection step hands to the next step (spec §4.9,
// S-2, plan §7.1): this run's guard session, not re-validated, and the
// selected set (at least one item, display order, raw values).
type selected struct {
	Session auth.Session
	Set     selection.Set
	// EarlierAccess is the access token that a delete-permission upgrade replaced
	// (UC-05 plan §3.3), empty when there was no upgrade. It is for redaction only.
	EarlierAccess ports.Secret
}

// selectRepositories is the selection step of "repops select": the permission
// of a listing. Commands that change repositories call selectRepositoriesFor
// with their own operation (UC-04 plan §3.2, P-2).
func selectRepositories(ctx context.Context, deps Deps, cfg viewTestConfig, name string,
	stdout, stderr io.Writer) (r selected, code int, ok bool) {
	return selectRepositoriesFor(ctx, deps, cfg, name, auth.OpList, stdout, stderr)
}

// selectRepositoriesFor is the selection step of "repops select" and of
// UC-04/UC-05 (spec §4.1, §4.9): terminal check (S-9) → guard and permission
// check of op → complete listing, exactly as "repops list" (AC-24) →
// selection view. ok is true only after continue with at least one selected;
// otherwise every message is already printed and code is the exit status. cfg
// is the runner's test-only configuration: zero in production (plan §6.3,
// QA-P3-15).
func selectRepositoriesFor(ctx context.Context, deps Deps, cfg viewTestConfig, name string, op auth.Operation,
	stdout, stderr io.Writer) (r selected, code int, ok bool) {
	// Before the guard: no credential read, no request (S-9).
	if !deps.Terminal.interactive() {
		printFailure(stderr, name, []string{msgSelectNeedsTerminal, msgSelectWhereToRun})
		return selected{}, ExitFailure, false
	}
	s, err := requireConnection(ctx, deps, name, stderr)
	if err != nil {
		return selected{}, ExitFailure, false
	}
	perm, ok := checkPermission(s, op, name, stderr)
	if !ok {
		return selected{}, ExitFailure, false
	}
	// The delete-permission upgrade runs before the listing (UC-05 spec §4.2
	// [OQ-1], plan §3.3). Only a deletion gets PermissionNeedsUpgrade: listing and
	// visibility never do, so their behavior is unchanged.
	var earlier ports.Secret
	if perm == auth.PermissionNeedsUpgrade {
		granted, code, ok := requestDeletePermission(ctx, deps, s, name, stdout, stderr)
		if !ok {
			return selected{}, code, false
		}
		earlier, s = s.Access, granted
		// [S-3] An interrupt that reached the upgrade's write leaves the new
		// credential stored and complete; the command cancels before the listing.
		if ctx.Err() != nil {
			printFailure(stderr, name, []string{msgUpgradeInterrupted})
			return selected{}, ExitCancelled, false
		}
	}
	repos, err := listing.ListOwned(ctx, deps.Gateway, s)
	if err != nil {
		printFailure(stderr, name, listFailure(err))
		return selected{}, ExitFailure, false
	}
	if len(repos) == 0 {
		// FR-08: the view never opens (A-5).
		io.WriteString(stdout, msgNoRepositories+"\n")
		return selected{}, ExitSuccess, false
	}
	sel, ok := newSelection(repos, stderr)
	if !ok {
		return selected{}, ExitFailure, false
	}
	// An interrupt after the listing and before the view (D-046, AC-28).
	if ctx.Err() != nil {
		printFailure(stderr, name, []string{msgSelectNotStarted, msgRunAgain})
		return selected{}, ExitFailure, false
	}
	res := runView(ctx, deps.Terminal, sel, deps.Location, cfg)
	// The ending decides, never the selection (spec §4.6): endingContinue
	// is latched only when selection.Continue returned ok (QA-V47).
	switch res.ending {
	case endingContinue:
		return selected{Session: s, Set: res.set, EarlierAccess: earlier}, ExitSuccess, true
	case endingCancel:
		printFailure(stderr, name, []string{msgSelectCancelled})
		return selected{}, ExitCancelled, false
	case endingNotStarted:
		printFailure(stderr, name, []string{msgSelectNotStarted, msgRunAgain})
		return selected{}, ExitFailure, false
	case endingError:
		// The Run error is not shown: only catalogue text (NFR-04).
		printFailure(stderr, name, []string{msgSelectTerminalFail, msgSelectTerminalTodo})
		return selected{}, ExitFailure, false
	default:
		// endingCrash (spec §4.11): the terminal is already restored; only
		// the short error, no panic value, no set.
		fmt.Fprintln(stderr, crashMessage)
		return selected{}, ExitFailure, false
	}
}

// newSelection builds the selection over a complete listing. A duplicate
// identifier is an internal error (QA-V47): the listing already refuses one
// (UC-02 S-12), so this path is unreachable unless that check is broken.
func newSelection(repos []model.RepoSnapshot, stderr io.Writer) (*selection.Selection, bool) {
	sel, err := selection.New(repos)
	if err != nil {
		fmt.Fprintln(stderr, crashMessage)
		return nil, false
	}
	return sel, true
}

// runSelect implements "repops select" (UC-03 §4.12, plan §4): the
// selection step, then the printed set on stdout. The set is rendered in
// memory first and written once (QA-P3-21), so a crash while building it
// prints no name; the cli.run handler shows crashMessage. Printing does not
// check the context: an interrupt after continue lets it complete (S-4,
// AC-28).
func runSelect(ctx context.Context, deps Deps, cfg viewTestConfig, stdout, stderr io.Writer) int {
	r, code, ok := selectRepositories(ctx, deps, cfg, "select", stdout, stderr)
	if !ok {
		return code
	}
	io.WriteString(stdout, renderSelected(r.Set.Items(), cfg.onPrintItem))
	return ExitSuccess
}

// renderSelected is the printed set (S-1, A-4): one sanitized, unclipped
// name per line in display order, an empty line, then the count. No
// identifier is printed. onItem is a test hook (nil in production) that
// runs after each name is added.
func renderSelected(items []model.RepoSnapshot, onItem func()) string {
	var b strings.Builder
	for _, it := range items {
		b.WriteString(text.Sanitize(it.Name).String())
		b.WriteString("\n")
		if onItem != nil {
			onItem()
		}
	}
	b.WriteString("\n")
	if len(items) == 1 {
		b.WriteString(msgSelectedOne)
	} else {
		fmt.Fprintf(&b, msgSelectedMany, len(items))
	}
	b.WriteString("\n")
	return b.String()
}
