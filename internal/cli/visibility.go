package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	visop "github.com/LorenaMuralha23/repops/internal/core/visibility"
)

// "repops visibility" (UC-04 spec §4.1, plan §3, §7, §8): the first production
// caller of the batch executor. The command only joins what exists: the
// selection step of UC-03 with the permission of a visibility change, the
// prompts and preview (visibilitypreview.go, prompt.go), the visibility
// operation (core/visibility) and runBatch (batch.go).

// visibilityTestConfig is the command's test-only configuration (plan §3.1,
// §9.1). It is unexported, its zero value is production, and nothing outside
// _test.go files sets it: defaultCommands passes the zero value, and no
// environment variable, flag or Deps field reaches it (QA-P3-15).
type visibilityTestConfig struct {
	// view configures the real selection view (viewTestConfig of UC-03).
	view viewTestConfig
	// selectStep replaces the selection step (a fake caller returning a selected
	// value) for the tests that need a controlled clock, which cannot run the
	// real view (plan §9.1 point 2). nil means selectRepositoriesFor with the
	// permission of a visibility change. cfg is the view configuration.
	selectStep func(ctx context.Context, deps Deps, cfg viewTestConfig, name string,
		stdout, stderr io.Writer) (selected, int, bool)
	// batch replaces runBatch so a test can record the batchConfig (AC-15). nil
	// means runBatch.
	batch func(ctx context.Context, stdout, stderr io.Writer, c plan.Confirmed, cfg batchConfig) int
}

// runVisibility is "repops visibility". Step numbers are those of plan §3.2.
// Everything before the confirmation returns an integer already printed for
// (cancel 4, failure 1, nothing to change 0); after an accepted confirmation
// the result is runBatch's. exec.Execute is never called from here.
func runVisibility(ctx context.Context, deps Deps, cfg visibilityTestConfig, stdout, stderr io.Writer) int {
	// Step 1b: a programming error, never true in production, checked before
	// anything else (no terminal, credential or request).
	if deps.Repositories == nil {
		fmt.Fprintln(stderr, crashMessage)
		return ExitFailure
	}
	// Steps 2 to 6: terminal check, guard, permission "repo", complete listing
	// and the selection view, as "repops select" does.
	step := cfg.selectStep
	if step == nil {
		step = func(ctx context.Context, deps Deps, cfg viewTestConfig, name string,
			stdout, stderr io.Writer) (selected, int, bool) {
			return selectRepositoriesFor(ctx, deps, cfg, name, auth.OpVisibility, stdout, stderr)
		}
	}
	r, code, ok := step(ctx, deps, cfg.view, visibilityName, stdout, stderr)
	if !ok {
		return code
	}

	// Steps 7 to 9: target, preview, confirmation. No request, no store read and
	// no store write happens in between (spec §4.1).
	p := newPrompter(deps.Terminal, stdout)
	target, code, ok := askTarget(ctx, p, stderr)
	if !ok {
		return code
	}
	op := visop.New(deps.Repositories, target)
	pv := plan.NewPreview(op.Kind(), r.Set.Items())
	conf, code, ok := previewChange(ctx, p, pv, []string{r.Session.Access.Reveal()}, stderr)
	if !ok {
		return code
	}

	// Step 10: right after Confirm, with no code and no context check in
	// between (spec §4.8). Nothing discards input after the accepted answer: a
	// line typed after it stays for the shell.
	batch := cfg.batch
	if batch == nil {
		batch = runBatch
	}
	return batch(ctx, stdout, stderr, conf, batchConfig{
		Operation: op,
		Gateway:   deps.Gateway,
		Store:     deps.Store,
		Session:   r.Session, // the guard's session of this run, a refreshed token included
		// EarlierAccess: empty, UC-04 never upgrades the credential (S-9).
		GOOS: deps.GOOS,
		// Copier: nil, a visibility change copies nothing.
	})
}
