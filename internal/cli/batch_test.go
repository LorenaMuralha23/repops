package cli

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-06 slice 6: runBatch with fakes (plan §8, level C). The tests that need
// time run inside a synctest bubble, so the one-second spacing costs nothing.

// The signal package starts its goroutine on the first Notify. If that were
// inside a bubble, the bubble could never end. Start it here, outside any.
func init() { holdSIGPIPE()() }

// Sentinels that are not shaped like a GitHub token, so that only the
// credentials of the run can make them disappear.
const (
	batchToken      = "batch-session-token-0001"
	batchEarlier    = "batch-earlier-token-0002"
	batchRefresh    = "batch-refresh-token-0003"
	batchNewToken   = "batch-renewed-token-0004"
	batchNewRefresh = "batch-renewed-refresh-0005"
	batchPanic      = "BATCH-PANIC-VALUE-0006"
)

const (
	stoppingNotice = "repops: stopping: no new repository will be started."
	waitingNotice  = stoppingNotice + " Waiting for the change request that was already sent to finish."
)

var errBatchWrite = errors.New("batch test: write failed")

var batchToPrivate = plan.ChangeVisibility(plan.Private)

func batchRepo(id int64) model.RepoSnapshot {
	return model.RepoSnapshot{ID: id, Owner: "owner", Name: "repo-" + strconv.FormatInt(id, 10), Visibility: "PUBLIC"}
}

func batchState(r model.RepoSnapshot) ports.RepoState {
	return ports.RepoState{ID: r.ID, Owner: r.Owner, Name: r.Name, Visibility: strings.ToLower(r.Visibility),
		IsFork: ports.FlagOf(r.IsFork), IsArchived: ports.FlagOf(r.IsArchived)}
}

// lineRecorder is a writer that keeps what it gets, counts the writes, can fail from
// a given write on, and can run a hook after each write.
type lineRecorder struct {
	mu       sync.Mutex
	b        strings.Builder
	writes   int
	failFrom int // this write (1-based) and every later one fail; 0 = never
	onWrite  func(n int, s string)
	failed   chan struct{} // closed at the first failing write, when set
	once     sync.Once
}

func (r *lineRecorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	r.writes++
	n := r.writes
	fail := r.failFrom > 0 && n >= r.failFrom
	if !fail {
		r.b.Write(p)
	}
	hook := r.onWrite
	r.mu.Unlock()
	if hook != nil {
		hook(n, string(p))
	}
	if fail {
		if r.failed != nil {
			r.once.Do(func() { close(r.failed) })
		}
		return 0, errBatchWrite
	}
	return len(p), nil
}

func (r *lineRecorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

func (r *lineRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writes
}

// batchEnv is one runBatch with fakes: repositories 1..n whose reads match and
// whose change requests succeed.
type batchEnv struct {
	t      *testing.T
	op     plan.Operation
	repos  []model.RepoSnapshot
	fake   *execfake.Operation
	copier *execfake.Copier
	gw     *testfakes.Gateway
	store  *testfakes.Store
	out    *lineRecorder
	errOut *lineRecorder
	cfg    batchConfig
}

func newBatchEnv(t *testing.T, op plan.Operation, n int) *batchEnv {
	t.Helper()
	e := &batchEnv{t: t, op: op, out: &lineRecorder{}, errOut: &lineRecorder{}, gw: &testfakes.Gateway{},
		fake: &execfake.Operation{Op: op, Reads: map[int64][]execfake.ReadReply{},
			Changes: map[int64][]execfake.ChangeReply{}, States: map[int64][]execfake.StateReply{}},
		copier: &execfake.Copier{Copies: map[int64][]execfake.CopyReply{}, Refs: map[int64][]ports.RefResult{}}}
	e.store = testfakes.NewStore()
	e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(batchToken)})
	for id := int64(1); id <= int64(n); id++ {
		e.add(batchRepo(id))
	}
	e.cfg = batchConfig{Operation: e.fake, Copier: e.copier, Gateway: e.gw, Store: e.store, GOOS: "linux",
		Session: auth.Session{Login: "owner", Access: ports.NewSecret(batchToken)}}
	return e
}

// add appends a repository with a matching read and an accepted change.
func (e *batchEnv) add(r model.RepoSnapshot) {
	e.repos = append(e.repos, r)
	e.fake.Reads[r.ID] = []execfake.ReadReply{{State: batchState(r)}}
	e.fake.Changes[r.ID] = []execfake.ChangeReply{{Status: exec.ChangeAccepted}}
}

func (e *batchEnv) confirm() plan.Confirmed {
	e.t.Helper()
	p := plan.NewPreview(e.op, e.repos)
	answer := strconv.Itoa(p.EligibleCount())
	if e.op == batchToPrivate {
		answer = "y"
	}
	c, ok := p.Confirm(answer)
	if !ok {
		e.t.Fatal("the test preview was not confirmed")
	}
	return c
}

func (e *batchEnv) run(ctx context.Context) int {
	e.t.Helper()
	return runBatch(ctx, e.out, e.errOut, e.confirm(), e.cfg)
}

// stepLog lists the requests the fake operation recorded, "Method id".
func (e *batchEnv) stepLog() []string {
	var log []string
	for _, s := range e.fake.Steps {
		log = append(log, s.Method+" "+strconv.FormatInt(s.Repo.ID, 10))
	}
	return log
}

func (e *batchEnv) noSecrets(secrets ...string) {
	e.t.Helper()
	all := e.out.String() + e.errOut.String()
	for _, s := range append(secrets, batchToken, batchEarlier, batchRefresh, batchNewToken, batchNewRefresh, batchPanic) {
		if strings.Contains(all, s) {
			e.t.Errorf("the output holds the sentinel %q:\n%s", s, all)
		}
	}
}

func lineCount(s, line string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if l == line {
			n++
		}
	}
	return n
}

func mustNotContain(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(s, p) {
			t.Errorf("unexpected %q in:\n%s", p, s)
		}
	}
}

// AC-01 (level C): display order, one change per repository, the progress lines
// on stderr, the report on stdout in one write, exit 0.
func TestRunBatchProcessesTheConfirmedSetInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newBatchEnv(t, batchToPrivate, 3)
		if code := e.run(context.Background()); code != ExitSuccess {
			t.Fatalf("exit %d", code)
		}
		want := []string{"Read 1", "Change 1", "Read 2", "Change 2", "Read 3", "Change 3"}
		if got := e.stepLog(); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("steps %v, want %v", got, want)
		}
		if got := e.errOut.String(); got != "[1/3] owner/repo-1\n[2/3] owner/repo-2\n[3/3] owner/repo-3\n" {
			t.Errorf("stderr %q", got)
		}
		if e.out.count() != 1 {
			t.Errorf("the report was written with %d writes, want 1", e.out.count())
		}
		mustContain(t, e.out.String(), "Succeeded (3)", "  succeeded: 3", "  failed: 0")
		mustNotContain(t, e.out.String(), "Stopped")
		if e.gw.Calls != nil {
			t.Errorf("gateway calls: %v", e.gw.Calls)
		}
	})
}

// UC-06 section 5: the exit status follows the outcomes, 0, 3 or 1, never 4.
func TestRunBatchExitStatus(t *testing.T) {
	changed := func(e *batchEnv, id int64) {
		s := batchState(e.repos[id-1])
		s.Name = "renamed"
		e.fake.Reads[id] = []execfake.ReadReply{{State: s}}
	}
	for _, tc := range []struct {
		name   string
		script func(e *batchEnv)
		want   int
	}{
		{"all succeeded", func(*batchEnv) {}, ExitSuccess},
		{"one succeeded and one changed since the preview", func(e *batchEnv) { changed(e, 2) }, ExitPartial},
		{"none succeeded", func(e *batchEnv) { changed(e, 1); changed(e, 2); changed(e, 3) }, ExitFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := newBatchEnv(t, batchToPrivate, 3)
				tc.script(e)
				if code := e.run(context.Background()); code != tc.want {
					t.Errorf("exit %d, want %d\n%s", code, tc.want, e.out.String())
				}
			})
		})
	}
	t.Run("a skipped repository is not a failure", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 1)
			private := batchRepo(2)
			private.Visibility = "PRIVATE"
			e.add(private)
			if code := e.run(context.Background()); code != ExitSuccess {
				t.Errorf("exit %d", code)
			}
			mustContain(t, e.out.String(), "Skipped (1)", "Succeeded (1)")
		})
	})
}

// AC-17, QA-V100: a panic inside the executor leaves the report and only the
// short message, never the panic value, and the exit is never 0.
func TestRunBatchCrash(t *testing.T) {
	t.Run("during the second repository", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 3)
			e.fake.OnCall = func(_ context.Context, method string, id int64) error {
				if method == execfake.MethodChange && id == 2 {
					panic(batchPanic)
				}
				return nil
			}
			if code := e.run(context.Background()); code != ExitPartial {
				t.Errorf("exit %d, want 3", code)
			}
			out := e.out.String()
			mustContain(t, out, "Succeeded (1)", "Unknown (1)", "Not executed (not started) (1)",
				"detail: internal error", "  - verify on GitHub: ")
			if lineCount(e.errOut.String(), crashMessage) != 1 {
				t.Errorf("stderr: %q", e.errOut.String())
			}
			e.noSecrets()
		})
	})
	t.Run("before the first repository, with the credential still redacted", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 2)
			e.repos[0].Owner = "o-" + batchToken
			e.cfg.Store = panicStore{e.store}
			if code := e.run(context.Background()); code != ExitFailure {
				t.Errorf("exit %d, want 1", code)
			}
			mustContain(t, e.out.String(), "Not executed (not started) (2)", "o-"+text.Redacted+"/repo-1")
			if got := e.errOut.String(); got != crashMessage+"\n" {
				t.Errorf("stderr %q", got)
			}
			if len(e.fake.Steps) != 0 {
				t.Errorf("requests after a crash in the check: %v", e.stepLog())
			}
			e.noSecrets()
		})
	})
	t.Run("rendering the report panics: the minimal list and the message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 2)
			e.cfg.render = func(string, exec.Report) string { panic(batchPanic) }
			if code := e.run(context.Background()); code != ExitPartial {
				t.Errorf("exit %d, want 3 (all succeeded, but a crash is never 0)", code)
			}
			mustContain(t, e.out.String(), "Partial list", "  owner/repo-1: succeeded", "  owner/repo-2: succeeded")
			mustNotContain(t, e.out.String(), "Totals")
			if lineCount(e.errOut.String(), crashMessage) != 1 {
				t.Errorf("stderr: %q", e.errOut.String())
			}
			e.noSecrets()
		})
	})
	t.Run("an internal error without a panic is also shown", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 2)
			e.fake.Op = plan.ChangeVisibility(plan.Public) // not the confirmed operation: refused
			if code := e.run(context.Background()); code != ExitFailure {
				t.Errorf("exit %d, want 1", code)
			}
			mustContain(t, e.out.String(), "Not executed (not started) (2)", "reason: internal error")
			if lineCount(e.errOut.String(), crashMessage) != 1 || len(e.fake.Steps) != 0 {
				t.Errorf("stderr %q, steps %v", e.errOut.String(), e.stepLog())
			}
		})
	})
}

// panicStore panics when read, as a crash in the pre-execution check.
type panicStore struct{ *testfakes.Store }

func (panicStore) Load() (ports.Credential, error) { panic(batchPanic) }

// D-058, spec 4.9 and 5, end to end: the report's notice only for an interrupt
// that cut something short; the stopping notice on stderr is separate.
func TestRunBatchInterrupt(t *testing.T) {
	cancelAt := func(e *batchEnv, cancel context.CancelFunc, method string, id int64) {
		e.fake.OnCall = func(_ context.Context, m string, i int64) error {
			if m == method && i == id {
				cancel()
				synctest.Wait() // the notice is written before the request goes on
			}
			return nil
		}
	}
	t.Run("during the last change: its real outcome, no notice in the report", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := newBatchEnv(t, batchToPrivate, 3)
			cancelAt(e, cancel, execfake.MethodChange, 3)
			if code := e.run(ctx); code != ExitSuccess {
				t.Errorf("exit %d, want 0", code)
			}
			mustContain(t, e.out.String(), "Succeeded (3)")
			mustNotContain(t, e.out.String(), "Stopped", "interrupted")
			if lineCount(e.errOut.String(), waitingNotice) != 1 {
				t.Errorf("stderr %q", e.errOut.String())
			}
			if e.fake.Count(execfake.MethodChange, 3) != 1 {
				t.Error("the change request was not sent once")
			}
		})
	})
	t.Run("during the second revalidation: it is cut short, the third is not started", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := newBatchEnv(t, batchToPrivate, 3)
			e.fake.OnCall = func(ctx context.Context, m string, i int64) error {
				if m == execfake.MethodRead && i == 2 {
					cancel()
					synctest.Wait()
				}
				return ctx.Err()
			}
			if code := e.run(ctx); code != ExitPartial {
				t.Errorf("exit %d, want 3", code)
			}
			out := e.out.String()
			mustContain(t, out, "Stopped: interrupted", "Succeeded (1)", "Failed (1)", "Not executed (not started) (1)")
			if lineCount(e.errOut.String(), stoppingNotice) != 1 {
				t.Errorf("stderr %q", e.errOut.String())
			}
			mustNotContain(t, e.errOut.String(), "Waiting")
			if e.fake.Count(execfake.MethodChange, 2) != 0 || e.fake.Count(execfake.MethodRead, 3) != 0 {
				t.Errorf("requests after the interrupt: %v", e.stepLog())
			}
		})
	})
	t.Run("without a success the exit is 1", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := newBatchEnv(t, batchToPrivate, 2)
			e.fake.OnCall = func(ctx context.Context, m string, i int64) error {
				cancel()
				return ctx.Err()
			}
			if code := e.run(ctx); code != ExitFailure {
				t.Errorf("exit %d, want 1", code)
			}
		})
	})
	t.Run("before the call: every repository is not executed, with the notice once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			e := newBatchEnv(t, batchToPrivate, 2)
			if code := e.run(ctx); code != ExitFailure {
				t.Errorf("exit %d, want 1", code)
			}
			mustContain(t, e.out.String(), "Stopped: interrupted", "Not executed (not started) (2)")
			if lineCount(e.errOut.String(), stoppingNotice) != 1 || len(e.fake.Steps) != 0 {
				t.Errorf("stderr %q, steps %v", e.errOut.String(), e.stepLog())
			}
		})
	})
}

// QA-V92 (c): a repository can be announced and then not executed, when the
// interrupt arrives during its progress line. The notice names no repository.
func TestRunBatchAnnouncedThenNotExecuted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e := newBatchEnv(t, batchToPrivate, 3)
		e.errOut.onWrite = func(n int, s string) {
			if strings.HasPrefix(s, "[2/3]") {
				// No synctest.Wait here: the progress line holds the writer lock, so
				// the notice waits for it, and the report waits for the notice.
				cancel()
			}
		}
		if code := e.run(ctx); code != ExitPartial {
			t.Errorf("exit %d, want 3", code)
		}
		out := e.out.String()
		mustContain(t, out, "Succeeded (1)", "Not executed (not started) (2)", "Stopped: interrupted", "owner/repo-2")
		if e.fake.Count(execfake.MethodRead, 2) != 0 {
			t.Error("the announced repository was started")
		}
		if got := e.errOut.String(); got != "[1/3] owner/repo-1\n[2/3] owner/repo-2\n"+stoppingNotice+"\n" {
			t.Errorf("stderr %q", got)
		}
	})
}

// S-10, QA-V92 (d): further interrupts change nothing. Here the run context is
// cancelled again, and a real second signal is sent in the child-process test.
func TestRunBatchSecondInterruptChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e := newBatchEnv(t, batchToPrivate, 2)
		e.fake.OnCall = func(_ context.Context, m string, i int64) error {
			if m == execfake.MethodChange && i == 2 {
				cancel()
				synctest.Wait()
				cancel()
				cancel()
				synctest.Wait()
			}
			return nil
		}
		if code := e.run(ctx); code != ExitSuccess {
			t.Errorf("exit %d", code)
		}
		if lineCount(e.errOut.String(), waitingNotice) != 1 || strings.Count(e.errOut.String(), "stopping") != 1 {
			t.Errorf("stderr %q", e.errOut.String())
		}
		if e.fake.Count(execfake.MethodChange, 2) != 1 {
			t.Error("the change request was not sent once")
		}
	})
}

// A signal after the report phase began changes nothing either: the notice of
// a signal that arrives after Execute returned is never written.
func TestRunBatchNoNoticeAfterTheExecutionEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e := newBatchEnv(t, batchToPrivate, 1)
		e.cfg.render = func(goos string, r exec.Report) string {
			cancel() // an interrupt while the report is rendered
			synctest.Wait()
			return renderReportFor(goos, r)
		}
		if code := e.run(ctx); code != ExitSuccess {
			t.Errorf("exit %d", code)
		}
		mustNotContain(t, e.errOut.String(), "stopping")
	})
}

// AC-30 (level C), S-14: the progress line before 3 fails.
func TestRunBatchOutputFailure(t *testing.T) {
	t.Run("the progress line before the third repository", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 3)
			e.errOut.failFrom = 3
			if code := e.run(context.Background()); code != ExitPartial {
				t.Errorf("exit %d, want 3", code)
			}
			mustContain(t, e.out.String(), "Stopped: output failed", "Succeeded (2)", "Not executed (not started) (1)",
				"reason: output failed")
			if e.fake.Count(execfake.MethodRead, 3) != 0 {
				t.Error("a request was sent for the third repository")
			}
		})
	})
	t.Run("a failed stopping notice also stops the batch, and wins over the interrupt", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := newBatchEnv(t, batchToPrivate, 3)
			e.errOut.failFrom = 2
			e.fake.OnCall = func(_ context.Context, m string, i int64) error {
				if m == execfake.MethodChange && i == 1 {
					cancel()
					synctest.Wait()
				}
				return nil
			}
			if code := e.run(ctx); code != ExitPartial {
				t.Errorf("exit %d, want 3", code)
			}
			mustContain(t, e.out.String(), "Stopped: output failed", "Succeeded (1)", "Not executed (not started) (2)")
			mustNotContain(t, e.out.String(), "reason: interrupted")
		})
	})
	t.Run("standard output fails: the report is attempted, the exit follows the outcomes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			e := newBatchEnv(t, batchToPrivate, 2)
			e.out.failFrom = 1
			if code := e.run(context.Background()); code != ExitSuccess {
				t.Errorf("exit %d, want 0", code)
			}
			if e.out.count() != 1 {
				t.Errorf("%d attempts to write the report", e.out.count())
			}
			mustContain(t, e.errOut.String(), "the report could not be written to standard output")
			if len(e.fake.Steps) != 4 {
				t.Errorf("steps %v: a failed output must not change the batch", e.stepLog())
			}
		})
	})
	t.Run("a panicking writer in the notice does not harm the run", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e := newBatchEnv(t, batchToPrivate, 2)
			e.errOut.onWrite = func(_ int, s string) {
				if strings.Contains(s, "stopping") {
					panic(batchPanic)
				}
			}
			e.fake.OnCall = func(_ context.Context, m string, i int64) error {
				if m == execfake.MethodChange && i == 1 {
					cancel()
					synctest.Wait()
				}
				return nil
			}
			if code := e.run(ctx); code != ExitPartial {
				t.Errorf("exit %d, want 3", code)
			}
			mustNotContain(t, e.errOut.String(), crashMessage)
			mustContain(t, e.out.String(), "Succeeded (1)", "Not executed (not started) (1)")
			e.noSecrets()
		})
	})
}

// AC-12 (level C), QA-V92 (d): each pre-execution failure shows its reason and
// the log-in step, sends no request, and leaks no credential.
func TestRunBatchCredentialStops(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func(e *batchEnv)
		reason string
	}{
		{"unreadable", func(e *batchEnv) { e.store.LoadErr = errors.New("raw failure " + batchToken) },
			"credential could not be read"},
		{"changed", func(e *batchEnv) {
			e.store.Put(testfakes.StoreAccount, ports.Credential{Access: ports.NewSecret("another-token")})
		}, "stored credential changed"},
		{"rejected", func(e *batchEnv) {
			e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(batchToken),
				Refresh: ports.NewSecret(batchRefresh), AccessExpiresAt: time.Now().Add(time.Minute)})
			e.gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
		}, "credential rejected"},
		{"not saved", func(e *batchEnv) {
			e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(batchToken),
				Refresh: ports.NewSecret(batchRefresh), AccessExpiresAt: time.Now().Add(time.Minute)})
			e.gw.Refreshes = []testfakes.TokenReply{{Tokens: ports.TokenSet{Access: ports.NewSecret(batchNewToken),
				Refresh: ports.NewSecret(batchNewRefresh), AccessExpiresIn: 8 * time.Hour}}}
			e.store.SaveErr = errors.New("disk " + batchNewToken)
		}, "credential could not be saved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				e := newBatchEnv(t, batchToPrivate, 2)
				tc.script(e)
				if code := e.run(context.Background()); code != ExitFailure {
					t.Errorf("exit %d, want 1", code)
				}
				mustContain(t, e.out.String(), "Not executed (not started) (2)", "reason: "+tc.reason,
					"  - "+tc.reason+": log in again.")
				if len(e.fake.Steps) != 0 || e.errOut.String() != "" {
					t.Errorf("steps %v, stderr %q", e.stepLog(), e.errOut.String())
				}
				e.noSecrets()
			})
		})
	}
}

// AC-22, QA-V92 (e): the session, the earlier token and the renewed pair are the
// credentials of the run; the requests use the renewed token; nothing shown holds
// any of them in the report. (The progress lines have their own test below.)
func TestRunBatchRedactsTheCredentialsOfTheRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newBatchEnv(t, batchToPrivate, 2)
		e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(batchToken),
			Refresh: ports.NewSecret(batchRefresh), AccessExpiresAt: time.Now().Add(time.Minute)})
		e.gw.Refreshes = []testfakes.TokenReply{{Tokens: ports.TokenSet{Access: ports.NewSecret(batchNewToken),
			Refresh: ports.NewSecret(batchNewRefresh), AccessExpiresIn: 8 * time.Hour}}}
		e.cfg.EarlierAccess = ports.NewSecret(batchEarlier)
		e.repos[1].Owner = "x-" + batchEarlier
		e.fake.Reads[2] = []execfake.ReadReply{{State: batchState(e.repos[1])}}
		e.fake.Reads[1] = []execfake.ReadReply{{Err: &ports.UnexpectedError{Status: 400,
			Detail: text.Sanitize("bad " + batchNewToken + " " + batchEarlier + " " + batchToken + " " + batchRefresh +
				" " + batchNewRefresh)}}}
		if code := e.run(context.Background()); code != ExitPartial {
			t.Errorf("exit %d, want 3\n%s", code, e.out.String())
		}
		mustContain(t, e.out.String(), "unexpected response from GitHub: bad "+text.Redacted, text.Redacted+"/repo-2")
		mustContain(t, e.errOut.String(), "[2/2] x-"+text.Redacted+"/repo-2")
		for _, s := range e.fake.Steps {
			if s.Access.Reveal() != batchNewToken {
				t.Errorf("%s used %q, want the renewed token", s.Method, s.Access.Reveal())
			}
		}
		e.noSecrets()
	})
}

// A hand-off that is refused still redacts the credentials the caller passed.
func TestRunBatchRefusedHandoffRedactsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newBatchEnv(t, batchToPrivate, 1)
		e.repos[0].Owner = "o-" + batchToken + "-" + batchEarlier
		e.cfg.EarlierAccess = ports.NewSecret(batchEarlier)
		e.cfg.Operation = nil
		if code := e.run(context.Background()); code != ExitFailure {
			t.Errorf("exit %d, want 1", code)
		}
		mustContain(t, e.out.String(), "reason: internal error")
		e.noSecrets()
	})
}

// A hostile name is one entry and one progress line, with no raw control.
func TestRunBatchHostileNames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newBatchEnv(t, batchToPrivate, 1)
		hostile := batchRepo(2)
		hostile.Name = "evil\n[9/9] forged/line\x1b[2J\u202e"
		e.add(hostile)
		if code := e.run(context.Background()); code != ExitSuccess {
			t.Errorf("exit %d", code)
		}
		assertNoRawControl(t, e.out.String()+e.errOut.String())
		if got := strings.Count(e.errOut.String(), "\n"); got != 2 {
			t.Errorf("%d progress lines, want 2:\n%q", got, e.errOut.String())
		}
	})
}

// QA-V92 (a): the observer's two flags are read by one goroutine and written by
// another. Hammered here; a race detector (not available on this machine, no C
// compiler) would flag a plain field.
func TestBatchObserverFlagsAreShared(t *testing.T) {
	o := &batchObserver{w: &lineRecorder{}}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 1000 {
				o.ChangeInFlight(i%2 == 0)
				_ = o.OutputFailed()
			}
		}()
		go func() {
			defer wg.Done()
			for range 100 {
				o.notice()
				_ = o.Starting(1, 2, batchRepo(1))
			}
		}()
	}
	wg.Wait()
	if o.OutputFailed() {
		t.Error("output failed without a failing writer")
	}
	bad := &batchObserver{w: &lineRecorder{failFrom: 1}}
	if err := bad.Starting(1, 1, batchRepo(1)); err == nil || !bad.OutputFailed() {
		t.Error("a failed progress line was not remembered")
	}
	bad = &batchObserver{w: &lineRecorder{failFrom: 1}}
	bad.notice()
	if !bad.OutputFailed() {
		t.Error("a failed stopping notice was not remembered")
	}
}

func TestExitStatusOfAClass(t *testing.T) {
	for class, want := range map[status.Class]int{
		status.ClassSuccess: ExitSuccess, status.ClassPartial: ExitPartial, status.ClassFailure: ExitFailure,
		0: ExitFailure, status.Class(99): ExitFailure, // an unknown class fails closed
	} {
		if got := exitStatus(class); got != want {
			t.Errorf("exitStatus(%v) = %d, want %d", class, got, want)
		}
	}
}

// QA-V102: every credential of the run is redacted from the progress line: the
// session token alone, the earlier token, the stored refresh token and the
// renewed access and refresh tokens (the last two are learned in the check).
func TestRunBatchRedactsEveryCredentialInProgressLines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tokens := []string{batchToken, batchEarlier, batchRefresh, batchNewToken, batchNewRefresh}
		e := newBatchEnv(t, batchToPrivate, 0)
		for i, tok := range tokens {
			r := batchRepo(int64(i + 1))
			r.Owner = "x-" + tok
			e.add(r)
		}
		e.store.Put(testfakes.StoreAccount, ports.Credential{Login: "owner", Access: ports.NewSecret(batchToken),
			Refresh: ports.NewSecret(batchRefresh), AccessExpiresAt: time.Now().Add(time.Minute)})
		e.gw.Refreshes = []testfakes.TokenReply{{Tokens: ports.TokenSet{Access: ports.NewSecret(batchNewToken),
			Refresh: ports.NewSecret(batchNewRefresh), AccessExpiresIn: 8 * time.Hour}}}
		e.cfg.EarlierAccess = ports.NewSecret(batchEarlier)
		if code := e.run(context.Background()); code != ExitSuccess {
			t.Fatalf("exit %d\n%s", code, e.out.String())
		}
		for i := range tokens {
			want := "[" + strconv.Itoa(i+1) + "/5] x-" + text.Redacted + "/repo-" + strconv.Itoa(i+1) + "\n"
			if !strings.Contains(e.errOut.String(), want) {
				t.Errorf("progress line %d is not redacted:\n%s", i+1, e.errOut.String())
			}
		}
		e.noSecrets()
	})
}

// QA-V103: batchConfig.GOOS reaches the renderer: the restore commands take the
// form of the system given.
func TestRunBatchGOOSSelectsTheRestoreForm(t *testing.T) {
	for _, tc := range []struct {
		goos, path string
		want       []string
	}{
		{"linux", "/backups/repo 1", []string{"git clone '/backups/repo 1' NEW_FOLDER"}},
		{"windows", `C:\backups\repo 1`, []string{`git clone "C:\backups\repo 1" NEW_FOLDER`,
			"These commands are for PowerShell or cmd."}},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				op := plan.DeleteWithCopy("backups")
				e := newBatchEnv(t, op, 1)
				e.fake.Op = op
				e.op = op
				e.fake.Reads[1] = append(e.fake.Reads[1], e.fake.Reads[1][0])
				e.copier.Copies[1] = []execfake.CopyReply{{Result: ports.CopyResult{Status: ports.CopyVerified, CopyPath: tc.path}}}
				e.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsMatch}}
				e.cfg.GOOS = tc.goos
				if code := e.run(context.Background()); code != ExitSuccess {
					t.Fatalf("exit %d\n%s", code, e.out.String())
				}
				mustContain(t, e.out.String(), tc.want...)
			})
		})
	}
}

// QA-V105: the minimal list of a crashed rendering is redacted and sanitized
// like the report.
func TestFallbackListRedactsAndSanitizes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newBatchEnv(t, batchToPrivate, 1)
		e.repos[0].Owner = "o-" + batchToken + "\x1b[2J\n[9/9] forged"
		e.fake.Reads[1] = []execfake.ReadReply{{State: batchState(e.repos[0])}}
		e.cfg.render = func(string, exec.Report) string { panic(batchPanic) }
		e.run(context.Background())
		out := e.out.String()
		mustContain(t, out, "Partial list", "o-"+text.Redacted)
		mustNotContain(t, out, batchToken, "\x1b")
		assertNoRawControl(t, out)
		if strings.Count(out, "\n") != 2 {
			t.Errorf("the entry is not one line:\n%q", out)
		}
	})
}

// QA-V105: a notice that started is finished before the report is written, even
// when its write is slow.
func TestRunBatchNoticeIsWrittenBeforeTheReport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		e := newBatchEnv(t, batchToPrivate, 1)
		var mu sync.Mutex
		var order []string
		mark := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
		e.errOut.onWrite = func(_ int, s string) {
			if strings.Contains(s, "stopping") {
				time.Sleep(time.Second) // a slow terminal
				mark("notice")
			}
		}
		e.out.onWrite = func(int, string) { mark("report") }
		e.run(ctx)
		mu.Lock()
		defer mu.Unlock()
		if strings.Join(order, ",") != "notice,report" {
			t.Errorf("order %v, want the notice before the report", order)
		}
	})
}
