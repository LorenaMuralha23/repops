package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Batch wiring (UC-06 plan §6.7, slice 6): the signals, the progress line, the
// stopping notice, SIGPIPE, the report and the exit status around exec.Execute.
// runBatch has no production caller until #13 and #14, which call it right
// after the confirmation is accepted.

// batchConfig is what runBatch needs besides the confirmed set.
type batchConfig struct {
	// Operation, Copier, Gateway and Store are the ports of exec.Config.
	Operation exec.Operation
	Copier    ports.LocalCopier
	Gateway   ports.GitHubGateway
	Store     ports.CredentialStore
	// Session is the connection the run is using: the guard's, or the one that
	// auth.UpgradeDelete returned. EarlierAccess is the access token that an
	// upgrade replaced, or empty. Both are redacted from everything shown.
	Session       auth.Session
	EarlierAccess ports.Secret
	// GOOS selects the form of the restore commands: Deps.GOOS, which
	// cmd/repops sets from runtime.GOOS.
	GOOS string

	// render is the report renderer; nil means renderReportFor. A test hook for
	// the path where rendering panics.
	render func(goos string, r exec.Report) string
}

// runBatch executes the confirmed set and returns the exit status (ADR-0008).
//
// ctx is the run context of SignalContext: Ctrl+C, Ctrl+Break and SIGTERM
// cancel it, and its subscription stays active, so a second signal changes
// nothing until the report is written (S-10). Progress lines and the stopping
// notice go to stderr; the report goes to stdout, in one write; a panic leaves
// only crashMessage on stderr besides the report (QA-V100).
func runBatch(ctx context.Context, stdout, stderr io.Writer, c plan.Confirmed, cfg batchConfig) int {
	// From before the first line until the report is written, a write to a
	// closed pipe returns an error instead of ending the process (S-14).
	release := holdSIGPIPE()
	defer release()

	obs := &batchObserver{w: stderr}
	obs.setSecrets([]ports.Secret{cfg.Session.Access, cfg.EarlierAccess})

	// The stopping notice is written when the interrupt arrives, on its own
	// goroutine, so a request that is blocking does not delay it (D-056 D-6).
	noticeDone := make(chan struct{})
	stopNotice := context.AfterFunc(ctx, func() {
		defer close(noticeDone)
		obs.notice()
	})

	report := exec.Execute(ctx, c, exec.Config{
		Operation: cfg.Operation, Copier: cfg.Copier, Gateway: cfg.Gateway, Store: cfg.Store,
		Session: cfg.Session, EarlierAccess: cfg.EarlierAccess, Observer: obs,
		OnCredentials: obs.setSecrets, // the renewed pair too (QA-V102)
	})

	// The notice that already started finishes before the report is written, so
	// the two never interleave. One that did not start never runs: a signal
	// after this point is ignored.
	if !stopNotice() {
		<-noticeDone
	}

	// The caller's credentials are always redacted, even when the executor
	// returned before it learned them (a refused hand-off).
	report.Credentials = append(report.Credentials, cfg.Session.Access, cfg.EarlierAccess)

	render := cfg.render
	if render == nil {
		render = renderReportFor
	}
	out, rendered := renderGuarded(render, cfg.GOOS, report)
	crashed := report.InternalError
	if !rendered {
		// A rendering that panics is a crash: the minimal list instead, and the
		// exit status is never success.
		crashed, report.InternalError = true, true
		out = fallbackList(report)
	}
	if out != "" {
		if _, err := io.WriteString(stdout, out); err != nil {
			// Nothing else can be done with the report (S-14, SP-3); the exit
			// status still follows the outcomes. stderr may be broken too.
			_, _ = io.WriteString(stderr, "repops: the report could not be written to standard output.\n")
		}
	}
	if crashed {
		_, _ = io.WriteString(stderr, crashMessage+"\n")
	}
	return exitStatus(report.Class())
}

// exitStatus maps the exit class of a run (UC-06 §5, ADR-0008 item 1). Code 4
// is never produced here: a confirmed batch is never "cancelled". A class that
// is not known is a failure.
func exitStatus(c status.Class) int {
	switch c {
	case status.ClassSuccess:
		return ExitSuccess
	case status.ClassPartial:
		return ExitPartial
	default:
		return ExitFailure
	}
}

// renderGuarded renders the report; ok is false if the renderer panicked.
func renderGuarded(render func(string, exec.Report) string, goos string, r exec.Report) (out string, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = "", false
		}
	}()
	return render(goos, r), true
}

// fallbackList is the minimal report of a run whose rendering crashed: each
// repository with its outcome and paths, redacted and sanitized like the
// report. If building it panics too, it is empty and only crashMessage is shown.
func fallbackList(r exec.Report) (out string) {
	defer func() {
		if recover() != nil {
			out = ""
		}
	}()
	var secrets []string
	for _, s := range r.Credentials {
		secrets = append(secrets, s.Reveal())
	}
	clean := func(s string) string { return text.Sanitize(text.Redact(s, secrets)).String() }
	var b strings.Builder
	b.WriteString("Partial list (the report could not be built):\n")
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "  %s: %s\n", clean(e.Repo.Owner+"/"+e.Repo.Name), e.Outcome)
		if e.CopyPath != "" {
			fmt.Fprintf(&b, "      local copy: %s\n", clean(e.CopyPath))
		}
		if e.IncompleteFolder != "" {
			fmt.Fprintf(&b, "      incomplete copy folder: %s (not a copy)\n", clean(e.IncompleteFolder))
		}
	}
	return b.String()
}

// batchObserver follows the execution (exec.Observer). Its methods run on the
// executing goroutine; the stopping notice runs on the goroutine of
// context.AfterFunc. They share only the writer, behind a lock, and two
// atomic flags: no report data (QA-V92 (a)).
type batchObserver struct {
	w io.Writer
	// secrets is the credential set of the run, replaced as the executor learns
	// more; read by Starting, written by setSecrets, both on the executing
	// goroutine, atomically so that nothing depends on that.
	secrets atomic.Pointer[[]string]

	mu           sync.Mutex // serializes the writes to w
	outputFailed atomic.Bool
	inFlight     atomic.Bool
}

var _ exec.Observer = (*batchObserver)(nil)

// Starting writes the S-15 progress line before a repository starts. The name
// is redacted and sanitized: it is GitHub text.
func (o *batchObserver) Starting(position, total int, r model.RepoSnapshot) error {
	name := text.Sanitize(text.Redact(r.Owner+"/"+r.Name, o.redactionSet())).String()
	return o.write(fmt.Sprintf("[%d/%d] %s\n", position, total, name))
}

// setSecrets replaces the values redacted from the progress lines.
func (o *batchObserver) setSecrets(secrets []ports.Secret) {
	var values []string
	for _, s := range secrets {
		if !s.IsEmpty() {
			values = append(values, s.Reveal())
		}
	}
	o.secrets.Store(&values)
}

func (o *batchObserver) redactionSet() []string {
	if p := o.secrets.Load(); p != nil {
		return *p
	}
	return nil
}

func (o *batchObserver) ChangeInFlight(inFlight bool) { o.inFlight.Store(inFlight) }

func (o *batchObserver) OutputFailed() bool { return o.outputFailed.Load() }

// Recorded needs nothing here.
func (o *batchObserver) Recorded(int) {}

// write sends one line to stderr. A failure is remembered: no further
// repository starts (S-14).
func (o *batchObserver) write(s string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, err := io.WriteString(o.w, s); err != nil {
		o.outputFailed.Store(true)
		return err
	}
	return nil
}

// notice is the stopping notice (S-10), written when the interrupt arrives. It
// names no repository: whether one started is not known here. It has its own
// recover and touches no report data, so it cannot damage the run (ADR-0008
// item 3). The in-flight flag may already be set although the request is then
// not sent; the notice then says RepOps waits for a request that never leaves,
// which is harmless.
func (o *batchObserver) notice() {
	defer func() { _ = recover() }()
	msg := "repops: stopping: no new repository will be started."
	if o.inFlight.Load() {
		msg += " Waiting for the change request that was already sent to finish."
	}
	_ = o.write(msg + "\n")
}
