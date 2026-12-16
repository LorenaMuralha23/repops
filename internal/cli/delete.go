package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// "repops delete" (UC-05 spec §4.1, plan §3, §6): the second production caller of
// the batch executor and the first that uses the copy gate. The command only
// joins what exists: the selection step of UC-03 with the permission of a
// deletion (and its upgrade before the listing), the prompts and the preview
// (deleteprompts.go, deletepreview.go, prompt.go), the delete operation
// (core/deletion) and runBatch (batch.go).

// deleteTestConfig is the command's test-only configuration (plan §3.1). It is
// unexported, its zero value is production, and nothing outside _test.go files
// sets it: defaultCommands passes the zero value, and no environment variable,
// flag or Deps field reaches it (QA-P3-15).
type deleteTestConfig struct {
	// view configures the real selection view (viewTestConfig of UC-03).
	view viewTestConfig
	// selectStep replaces the selection step (a fake caller returning a selected
	// value) for the tests that need a controlled clock, which cannot run the
	// real view (UC-04 plan §9.1 point 2). nil means selectRepositoriesFor with
	// the permission of a deletion. cfg is the view configuration.
	selectStep func(ctx context.Context, deps Deps, cfg viewTestConfig, name string,
		stdout, stderr io.Writer) (selected, int, bool)
	// batch replaces runBatch so a test can record the batchConfig (AC-17). nil
	// means runBatch.
	batch func(ctx context.Context, stdout, stderr io.Writer, c plan.Confirmed, cfg batchConfig) int
}

// runDelete is "repops delete". Step numbers are those of plan §3.2. Everything
// before the confirmation returns an integer already printed for (cancel 4,
// failure 1); after an accepted confirmation the result is runBatch's.
// exec.Execute is never called from here.
func runDelete(ctx context.Context, deps Deps, cfg deleteTestConfig, stdout, stderr io.Writer) int {
	// Step 1b: a programming error, never true in production, checked before
	// anything else (no terminal, credential or request).
	if deps.Repositories == nil || deps.Copier == nil || deps.Git == nil {
		fmt.Fprintln(stderr, crashMessage)
		return ExitFailure
	}
	// Steps 2 to 6: terminal check, guard, permission "repo" and "delete_repo"
	// with the upgrade before the listing, complete listing and the selection
	// view, as "repops select" does.
	step := cfg.selectStep
	if step == nil {
		step = func(ctx context.Context, deps Deps, cfg viewTestConfig, name string,
			stdout, stderr io.Writer) (selected, int, bool) {
			return selectRepositoriesFor(ctx, deps, cfg, name, auth.OpDelete, stdout, stderr)
		}
	}
	r, code, ok := step(ctx, deps, cfg.view, deleteName, stdout, stderr)
	if !ok {
		return code
	}

	// Steps 7 to 10: copy choice, folder, git check, preview, confirmation. No
	// request, no store read and no store write happens in between (spec §4.1,
	// S-1). The earlier token of an upgrade is redacted too (plan §3.3).
	p := newPrompter(deps.Terminal, stdout)
	secrets := []string{r.Session.Access.Reveal(), r.EarlierAccess.Reveal()}
	chosen, code, ok := askDeleteOperation(ctx, p, folderEnv{goos: deps.GOOS}, r.Set.Items(), deps.Git, secrets, stderr)
	if !ok {
		return code
	}
	// The one place that builds the operation (plan §6): its Kind() is the chosen
	// operation, the folder included, which exec.Execute checks again. The copier
	// is the real one with a copy and nil without one.
	op := deletion.New(deps.Repositories, chosen)
	var copier ports.LocalCopier
	if chosen.Kind() == plan.KindDeleteWithCopy {
		copier = deps.Copier
	}
	pv := plan.NewPreview(op.Kind(), r.Set.Items())
	conf, code, ok := previewDelete(ctx, p, pv, secrets, stderr)
	if !ok {
		return code
	}

	// Step 11: right after Confirm, with no code and no context check in between
	// (spec §4.8). Nothing discards input after the accepted answer: a line typed
	// after it stays for the shell.
	batch := cfg.batch
	if batch == nil {
		batch = runBatch
	}
	return batch(ctx, stdout, stderr, conf, batchConfig{
		Operation:     op,
		Copier:        copier,
		Gateway:       deps.Gateway,
		Store:         deps.Store,
		Session:       r.Session,       // the guard's, or the one the upgrade returned
		EarlierAccess: r.EarlierAccess, // the replaced access token, or empty
		GOOS:          deps.GOOS,
	})
}
