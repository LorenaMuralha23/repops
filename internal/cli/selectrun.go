package cli

import (
	"context"
	"errors"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// viewResult is what the runner reports after the selection view closed.
// set holds items only when ending is endingContinue.
type viewResult struct {
	ending viewEnding
	set    selection.Set
	err    error // the Run error behind endingError
}

// viewTestConfig holds the runner's test-only inputs (UC-03 plan §6.3,
// QA-P3-15). It is unexported, its zero value is the production behavior,
// and nothing outside this package's _test.go files sets it: no environment
// variable, flag or Deps field reaches it.
type viewTestConfig struct {
	sized         bool // use width x height as the window size (the output is not a terminal)
	width, height int
	// filter sees every message before Update, on the program's goroutine
	// (state probes between messages, plan §8.1).
	filter func(tea.Model, tea.Msg) tea.Msg
	// started receives the program before it runs (Send, Kill for the
	// watchdog).
	started func(*tea.Program)
}

// runView runs the selection view over sel and returns its ending (UC-03
// plan §6.2). This is the minimal slice-2 runner: program options, the
// latched ending and the classification of a failed Run. Crash handling,
// the first-frame flag, input discard, environment scrubbing and the
// non-terminal EOF wrapper arrive in slice 3 (plan §10).
//
// in and out are the view's input and output: os.Stdin and os.Stdout in
// production, passed as they are, never wrapped (QA-P3-23).
func runView(ctx context.Context, in io.Reader, out io.Writer, sel *selection.Selection,
	loc *time.Location, cfg viewTestConfig) viewResult {
	m := newSelectModel(sel, loc)
	opts := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(in),
		tea.WithOutput(out),
		// One signal path: the run context (plan §6.2 step 2).
		tea.WithoutSignalHandler(),
		// RepOps' handler is the only one (spec §4.11, plan §6.3).
		tea.WithoutCatchPanics(),
	}
	if cfg.sized {
		opts = append(opts, tea.WithWindowSize(cfg.width, cfg.height))
	}
	if cfg.filter != nil {
		opts = append(opts, tea.WithFilter(cfg.filter))
	}
	p := tea.NewProgram(m, opts...)
	if cfg.started != nil {
		cfg.started(p)
	}
	_, err := p.Run()
	return classifyView(ctx, m, err)
}

// classifyView decides the ending from RepOps' own state, never from the
// selection (spec §4.6, plan §6.2 table without the slice-3 rows): a Run
// error that is not an interrupt and not caused by the cancelled run
// context is a terminal I/O error (no set); otherwise a latched continue
// hands off the set built at Enter; anything else is a cancel.
func classifyView(ctx context.Context, m *selectModel, err error) viewResult {
	if err != nil && !errors.Is(err, tea.ErrInterrupted) && ctx.Err() == nil {
		return viewResult{ending: endingError, err: err}
	}
	if m.ending == endingContinue {
		return viewResult{ending: endingContinue, set: m.set}
	}
	return viewResult{ending: endingCancel}
}
