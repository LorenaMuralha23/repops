package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// viewResult is what the runner reports after the selection view closed.
// set holds items only when ending is endingContinue.
type viewResult struct {
	ending viewEnding
	set    selection.Set
	err    error // the Run error behind endingError; never a panic value
}

// errInputClosed replaces io.EOF from a non-terminal view input (UC-03 plan
// §6.2 step 4). The terminal reader treats io.EOF as a normal end and stops
// reading silently, which would leave the view open with no input; any
// other error ends Run, so the runner classifies it as a terminal I/O error.
// It must not wrap io.EOF, or the reader would swallow it again.
var errInputClosed = errors.New("the view input was closed")

// errViewCrashed is the Run result after a recovered panic. The panic value
// is never part of it (spec §4.11).
var errViewCrashed = errors.New("the selection view stopped unexpectedly")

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
	// onInit runs inside Init, before the first View call (a delay there
	// lets a test cancel the run context before the first display).
	onInit func()
	// onUpdate runs at the start of every Update and may panic. A command
	// it returns runs before the model's own, through safeCmd.
	onUpdate func(tea.Msg) tea.Cmd
	// onView runs at the start of every View and may panic.
	onView func()
	// isTerminal replaces term.IsTerminal in the runner's input decision
	// (a test reports os.Stdin's descriptor as a terminal).
	isTerminal func(fd uintptr) bool
	// input receives the value the runner chose for tea.WithInput and
	// returns the reader the program actually reads (QA-V54).
	input func(io.Reader) io.Reader
	// onPrintItem runs after each name of the printed set is added to the
	// in-memory output of "repops select" (runSelect, QA-P3-21); it may
	// panic or cancel the run context.
	onPrintItem func()
}

// runState is what the runner owns while the view is open (plan §6.2,
// §6.3): the crash flag and the first-frame flag. The ending is decided from
// these flags, the Run error, the run context and the model's latched
// ending, never by reading the selection.
type runState struct {
	ctx  context.Context // the run context: cancelled by every signal path
	test viewTestConfig
	// crashed is set by safeCmd and by the recovery around Run. It wins
	// over every other condition, a latched continue included (A-2).
	crashed atomic.Bool
	// displayed is set by the first View call made while the ending is
	// pending and the run context is not cancelled (A-13, QA-P3-22).
	displayed atomic.Bool
}

// crashMsg tells the model that a command panicked. It carries no value.
type crashMsg struct{}

// safeCmd runs cmd and turns a panic inside it into the crash flag and a
// crashMsg (plan §6.3). Commands run on library goroutines, where, with the
// library's catcher disabled, an unrecovered panic would end the process
// before the terminal is restored. The panic value is discarded.
func (st *runState) safeCmd(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() (msg tea.Msg) {
		defer func() {
			if recover() != nil {
				st.crashed.Store(true)
				msg = crashMsg{}
			}
		}()
		return cmd()
	}
}

// viewed records the first display (plan §6.2 step 3). View runs on the
// goroutine that calls Run; the library calls it right after Init even if
// the run context was cancelled during Init, hence the context check.
func (st *runState) viewed(ending viewEnding) {
	if st.test.onView != nil {
		st.test.onView()
	}
	if ending == endingPending && st.ctx.Err() == nil {
		st.displayed.Store(true)
	}
}

// runView runs the selection view over sel on t and returns its ending
// (UC-03 plan §6.2, §6.3, §6.4).
//
// t.In is passed to the library as it is when it is a terminal file
// (os.Stdin in production, QA-P3-23); only non-terminal input is wrapped
// (programInput). The wrapping is decided on the input value itself, never
// on t.InIsTerminal (QA-P3-25).
func runView(ctx context.Context, t Terminal, sel *selection.Selection,
	loc *time.Location, cfg viewTestConfig) viewResult {
	st := &runState{ctx: ctx, test: cfg}
	m := newSelectModel(sel, loc)
	m.run = st
	env := scrubEnvironment()
	isTerminal := term.IsTerminal
	if cfg.isTerminal != nil {
		isTerminal = cfg.isTerminal
	}
	in := programInput(t.In, isTerminal)
	if cfg.input != nil {
		in = cfg.input(in)
	}
	opts := []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(in),
		tea.WithOutput(t.Out),
		tea.WithEnvironment(env),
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
	discard(t) // S-11: input typed before the view is not acted on
	p := tea.NewProgram(m, opts...)
	if cfg.started != nil {
		cfg.started(p)
	}
	err := runProgram(p, st)
	discard(t) // S-11: after the restore, before any output of the caller
	return classifyRun(ctx, st, m, err)
}

// discard calls the terminal's input discard, if it has one.
func discard(t Terminal) {
	if t.DiscardInput != nil {
		t.DiscardInput()
	}
}

// runProgram runs p and recovers a panic that escaped Run (Update and View
// run on this goroutine, plan §6.3): the value is discarded, never printed
// or stored; Kill runs the library's shutdown, which writes the mode resets
// and restores the console or termios state; the crash flag is set.
func runProgram(p *tea.Program, st *runState) (err error) {
	defer func() {
		if recover() != nil {
			st.crashed.Store(true)
			p.Kill()
			err = errViewCrashed
		}
	}()
	_, err = p.Run()
	return err
}

// classifyRun is the plan §6.2 ending table, first match wins: the crash
// flag; a cancelled run context before the first display (an interrupt
// before the view started, D-046, A-1); then the rows of classifyView.
func classifyRun(ctx context.Context, st *runState, m *selectModel, err error) viewResult {
	if st.crashed.Load() {
		return viewResult{ending: endingCrash}
	}
	if ctx.Err() != nil && !st.displayed.Load() {
		return viewResult{ending: endingNotStarted}
	}
	return classifyView(ctx, m, err)
}

// classifyView decides the ending from RepOps' own state, never from the
// selection (spec §4.6, plan §6.2 table without the crash and first-display
// rows): a Run error that is not an interrupt and not caused by the
// cancelled run context is a terminal I/O error (no set); otherwise a
// latched continue hands off the set built at Enter; anything else is a
// cancel.
func classifyView(ctx context.Context, m *selectModel, err error) viewResult {
	if err != nil && !errors.Is(err, tea.ErrInterrupted) && ctx.Err() == nil {
		return viewResult{ending: endingError, err: err}
	}
	if m.ending == endingContinue {
		return viewResult{ending: endingContinue, set: m.set}
	}
	return viewResult{ending: endingCancel}
}

// programInput is the value the runner passes to tea.WithInput (plan §6.2
// step 4). A file whose descriptor is a terminal is returned as it is: the
// library sets raw mode, and on Windows uses its console reader, only when
// the input value is that file (QA-P3-23). Any other input (pipes in tests)
// is wrapped so that io.EOF becomes errInputClosed. isTerminal is
// term.IsTerminal in the runner.
func programInput(in io.Reader, isTerminal func(fd uintptr) bool) io.Reader {
	if f, ok := in.(term.File); ok && isTerminal(f.Fd()) {
		return in
	}
	return eofIsError{r: in}
}

// eofIsError turns io.EOF from r into errInputClosed.
type eofIsError struct{ r io.Reader }

func (e eofIsError) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if errors.Is(err, io.EOF) {
		err = errInputClosed
	}
	return n, err
}

// scrubEnvironment removes the UI library's debug variables before the
// program is created (plan §6.3, QA-P3-04) and returns the environment the
// program gets. TEA_TRACE is read by tea.NewProgram with os.LookupEnv and
// would log every byte written to the terminal, repository names included;
// TEA_DEBUG is read only by the library's panic catcher, which is disabled.
// Both are removed from the process environment. The environment passed to
// the program also leaves out every other TEA_ key and UV_DEBUG (not read
// by this library version; a guard for upgrades).
func scrubEnvironment() []string {
	for _, k := range []string{"TEA_TRACE", "TEA_DEBUG"} {
		_ = os.Unsetenv(k)
	}
	return scrubbedEnviron(os.Environ())
}

// scrubbedEnviron returns env without TEA_* and UV_DEBUG entries. Names are
// compared in upper case, as Windows treats them.
func scrubbedEnviron(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		k = strings.ToUpper(k)
		if strings.HasPrefix(k, "TEA_") || k == "UV_DEBUG" {
			continue
		}
		out = append(out, kv)
	}
	return out
}
