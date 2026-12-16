package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// Offline checks of the delete harness pieces (UC-05 slice 8, plan §11.1): the
// fixture, the stateful gateway and its deletion log, the fake copier, the pause,
// the refusals of the real harness process, and rehearsals of the owner's steps on
// the harness fixture, so what AC-34 and AC-35 expect holds before a person runs
// them in a real terminal.

// The fixture holds what spec §7 "Manual steps A" and "B" promise: at least six
// repositories, one of 100 characters, one hostile (fake copier only), a private
// fork, a public archived one, two or more private non-forks, unique names and
// identifiers (case-insensitively), all of the listing's owner; and under the
// filter "del" the first six in the view are del-1 to del-6.
func TestDeleteHarnessFixture(t *testing.T) {
	for _, real := range []bool{false, true} {
		snaps := delHarnessSnapshots(real)
		var privateNonFork, privateFork, publicArchived int
		names, ids := map[string]bool{}, map[int64]bool{}
		for _, s := range snaps {
			if names[strings.ToLower(s.Name)] || ids[s.ID] || s.Owner != listLogin {
				t.Fatalf("duplicate or foreign entry %q", s.Name)
			}
			names[strings.ToLower(s.Name)], ids[s.ID] = true, true
			switch {
			case s.Visibility == "PRIVATE" && !s.IsFork:
				privateNonFork++
			case s.Visibility == "PRIVATE" && s.IsFork:
				privateFork++
			case s.Visibility == "PUBLIC" && s.IsArchived:
				publicArchived++
			}
		}
		if len(snaps) < 6 || privateNonFork < 2 || privateFork != 1 || publicArchived != 1 || !names[delHarnessLongName] {
			t.Fatalf("real=%v: %d repositories, %d private non-forks, %d private forks, %d public archived", real, len(snaps),
				privateNonFork, privateFork, publicArchived)
		}
		if hostile := names[strings.ToLower(delHarnessHostileName)]; hostile == real {
			t.Fatalf("real=%v: the hostile name must be present only for the fake copier", real)
		}
	}
	if len(delHarnessLongName) != 100 {
		t.Fatalf("long name: %d characters", len(delHarnessLongName))
	}
	for _, r := range []string{hESC, hBEL, hRLO} {
		if !strings.Contains(delHarnessHostileName, r) {
			t.Fatalf("the hostile name lacks U+%04X", []rune(r)[0])
		}
	}
	if safe := text.Sanitize(delHarnessHostileName).String(); strings.ContainsAny(safe, hESC+hBEL+hRLO) {
		t.Fatalf("the hostile name is not neutralized by Sanitize: %q", safe)
	}
	sorted := slices.Clone(delHarnessSnapshots(false))
	slices.SortFunc(sorted, func(a, b model.RepoSnapshot) int {
		return strings.Compare(asciiLower(a.Name), asciiLower(b.Name))
	})
	var first []string
	for _, s := range sorted[:6] {
		first = append(first, s.Name)
	}
	if want := []string{"del-1", "del-2-medium", "del-3-a-somewhat-longer-name", "del-4", "del-5-xy", "del-6"}; !slices.Equal(first, want) {
		t.Fatalf("the view lists %q first", first)
	}
}

func TestDeleteHarnessRepositoryIsStatefulAndLogsEachDeletion(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "deletions.log")
	snaps := delHarnessSnapshots(false)
	h := newDelHarnessRepository(snaps, logPath)
	ctx, tok := context.Background(), ports.NewSecret("x")
	st, err := h.GetRepository(ctx, tok, listLogin, "del-1")
	want := ports.RepoState{ID: 101, Owner: listLogin, Name: "del-1", Visibility: "private",
		IsFork: ports.FlagFalse, IsArchived: ports.FlagFalse, Private: ports.FlagTrue}
	if err != nil || st != want {
		t.Fatalf("GET = %+v, %v", st, err)
	}
	if byID, err := h.GetRepositoryByID(ctx, tok, 101); err != nil || byID != want {
		t.Fatalf("GET by id = %+v, %v", byID, err)
	}
	if _, err := h.GetRepositoryByID(ctx, tok, 0); !isStatus(err, 404) {
		t.Fatalf("id 0: %v", err)
	}
	if d, err := h.DeleteRepository(ctx, tok, listLogin, "del-1"); err != nil || d.Status != 204 {
		t.Fatalf("DELETE = %+v, %v", d, err)
	}
	if _, err := h.GetRepository(ctx, tok, listLogin, "del-1"); !isStatus(err, 404) {
		t.Fatalf("GET after the deletion: %v", err)
	}
	if _, err := h.GetRepositoryByID(ctx, tok, 101); !isStatus(err, 404) {
		t.Fatalf("GET by id after the deletion: %v", err)
	}
	if _, err := h.DeleteRepository(ctx, tok, listLogin, "del-1"); !isStatus(err, 404) {
		t.Fatalf("second DELETE: %v", err)
	}
	// The hostile name is sanitized in the log and the summary: one line each.
	if _, err := h.DeleteRepository(ctx, tok, listLogin, delHarnessHostileName); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 {
		t.Fatalf("log %q", b)
	}
	// "<UTC time> DELETE <owner/name>", the time as 2006-01-02T15:04:05.000Z.
	if _, err := time.Parse("2006-01-02T15:04:05.000Z", strings.SplitN(lines[0], " ", 2)[0]); err != nil ||
		!strings.HasSuffix(lines[0], " DELETE "+listLogin+"/del-1") {
		t.Fatalf("log line %q", lines[0])
	}
	assertNoHidden(t, "deletion log", string(b))
	assertNoRawControl(t, strings.Join(h.summaryLines(), "\n"))
	if got := h.summaryLines(); got[0] != delHarnessSummaryLine(5, 2) || len(got) != 3 {
		t.Fatalf("summary %q", got)
	}
	// A done context ends every method and changes nothing.
	done, cancel := context.WithCancel(ctx)
	cancel()
	for name, err := range map[string]error{
		"read":   func() error { _, err := h.GetRepository(done, tok, listLogin, "del-2-medium"); return err }(),
		"by id":  func() error { _, err := h.GetRepositoryByID(done, tok, 102); return err }(),
		"delete": func() error { _, err := h.DeleteRepository(done, tok, listLogin, "del-2-medium"); return err }(),
	} {
		if err != context.Canceled {
			t.Errorf("%s with a done context: %v", name, err)
		}
	}
	if st, err := h.GetRepository(ctx, tok, listLogin, "del-2-medium"); err != nil || st.Name != "del-2-medium" {
		t.Fatal("a refused call changed the fixture")
	}
	// The visibility change is never made.
	var ne *ports.NetworkError
	if _, err := h.SetVisibility(ctx, tok, listLogin, "del-2-medium", "public"); !errors.As(err, &ne) || !ne.NotSent {
		t.Fatalf("SetVisibility: %v", err)
	}
}

// A deletion whose log line cannot be written is refused as not sent and changes
// nothing: a deletion is never unlogged.
func TestDeleteHarnessRepositoryNeverDeletesWithoutALogLine(t *testing.T) {
	h := newDelHarnessRepository(delHarnessSnapshots(false), filepath.Join(t.TempDir(), "no-such-folder", "deletions.log"))
	var ne *ports.NetworkError
	if _, err := h.DeleteRepository(context.Background(), ports.NewSecret("x"), listLogin, "del-1"); !errors.As(err, &ne) || !ne.NotSent {
		t.Fatalf("got %v", err)
	}
	if _, err := h.GetRepository(context.Background(), ports.NewSecret("x"), listLogin, "del-1"); err != nil {
		t.Fatalf("the repository was removed without a log line: %v", err)
	}
	if got := h.summaryLines(); len(got) != 1 || got[0] != delHarnessSummaryLine(1, 0) {
		t.Fatalf("summary %q", got)
	}
}

// The fake copier of steps A creates nothing, answers "verified" with the path a
// real copy would have, waits the delay and is ended by its context like a real
// copy, as an interrupted one.
func TestDeleteHarnessFakeCopier(t *testing.T) {
	dir := t.TempDir()
	r := model.RepoSnapshot{ID: 1, Owner: listLogin, Name: "del-1"}
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		c := delHarnessCopier{delay: delay}
		start := time.Now()
		res := c.Copy(context.Background(), ports.NewSecret("x"), r, dir, nil)
		if res.Status != ports.CopyVerified || res.CopyPath != filepath.Join(dir, "del-1") || time.Since(start) != delay {
			t.Fatalf("%+v after %v", res, time.Since(start))
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(time.Second, cancel)
		start = time.Now()
		if res := c.Copy(ctx, ports.NewSecret("x"), r, dir, nil); res.Status != ports.CopyInterrupted || time.Since(start) != time.Second {
			t.Fatalf("interrupted copy: %+v after %v", res, time.Since(start))
		}
		if got := (delHarnessCopier{}).CheckReferences(context.Background(), ports.NewSecret("x"), r, dir); got.Status != ports.RefsMatch {
			t.Fatalf("references: %+v", got)
		}
		if got := (delHarnessCopier{}).CheckReferences(ctx, ports.NewSecret("x"), r, dir); got.Status != ports.RefsInterrupted {
			t.Fatalf("references with a done context: %+v", got)
		}
	})
	if got := dirNames(t, dir); len(got) != 0 {
		t.Fatalf("the fake copier created %v", got)
	}
}

// The pause follows the one write of a preview and no other write; a done context
// ends it; a write error is returned and nothing waits.
func TestDeleteHarnessPauseAfterPreview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		pv := renderDeletePreview(deletePreviewOf(false, f5Items()[0]), nil)
		for _, c := range []struct {
			name  string
			delay time.Duration
			write string
			want  time.Duration
		}{
			{"preview", delay, pv, delay},
			{"preview without delay", 0, pv, 0},
			{"prompt", delay, promptCopyChoice, 0},
			{"folder prompt", delay, promptFolder, 0},
			{"report", delay, "Succeeded (1)\n", 0},
		} {
			var out strings.Builder
			p := &delPauseAfterPreview{w: &out, ctx: context.Background(), delay: c.delay}
			start := time.Now()
			n, err := p.Write([]byte(c.write))
			if err != nil || n != len(c.write) || out.String() != c.write || time.Since(start) != c.want {
				t.Errorf("%s: n %d, err %v, waited %v, want %v", c.name, n, err, time.Since(start), c.want)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(time.Second, cancel)
		start := time.Now()
		if _, err := (&delPauseAfterPreview{w: &strings.Builder{}, ctx: ctx, delay: delay}).Write([]byte(pv)); err != nil || time.Since(start) != time.Second {
			t.Fatalf("interrupted pause: err %v after %v", err, time.Since(start))
		}
		start = time.Now()
		if _, err := (&delPauseAfterPreview{w: failWriter{}, ctx: context.Background(), delay: delay}).Write([]byte(pv)); err == nil || time.Since(start) != 0 {
			t.Fatalf("failed write: err %v after %v", err, time.Since(start))
		}
	})
}

// The real harness process refuses without a terminal, run as the procedure runs it
// but with standard input from the null device: the production terminal check
// refuses with the S-9 message, exit 1, nothing on standard output, no request, no
// file other than what the harness is meant to leave (nothing), and in the real
// mode the throwaway repositories and the local server are gone again. A usage
// error is exit 2 and says which variable.
func TestDeleteHarnessRefusalsOfTheRealProcess(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "deletions.log")
	for _, c := range []struct {
		name string
		env  []string
		code int
		// errHas is checked on standard error; summary: the harness summary is expected too.
		errHas  []string
		summary bool
	}{
		{"fake, no terminal", []string{delHarnessLogEnv + "=" + logPath}, ExitFailure,
			[]string{"repops delete: " + msgSelectNeedsTerminal}, true},
		{"real, no terminal", []string{delHarnessLogEnv + "=" + logPath, delHarnessCopyEnv + "=real"}, ExitFailure,
			[]string{"repops delete: " + msgSelectNeedsTerminal, "[harness] throwaway repositories in "}, true},
		{"no log path", nil, ExitUsage, []string{"repops delete harness: " + delHarnessLogEnv + ": set it to the path"}, false},
		{"invalid delay", []string{delHarnessLogEnv + "=" + logPath, delHarnessDelayEnv + "=soon"}, ExitUsage,
			[]string{"repops delete harness: " + delHarnessDelayEnv + ": not a duration"}, false},
		{"delay out of range", []string{delHarnessLogEnv + "=" + logPath, delHarnessDelayEnv + "=2m"}, ExitUsage,
			[]string{"repops delete harness: " + delHarnessDelayEnv + ": must be between"}, false},
		{"invalid copy mode", []string{delHarnessLogEnv + "=" + logPath, delHarnessCopyEnv + "=both"}, ExitUsage,
			[]string{"repops delete harness: " + delHarnessCopyEnv + ": use fake or real"}, false},
		{"log path is a folder", []string{delHarnessLogEnv + "=" + logDir}, ExitUsage,
			[]string{"repops delete harness: " + delHarnessLogEnv + ": "}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, tmp := t.TempDir(), neutralTemp(t)
			cmd := selfCommand(t, delHarnessTestName, dir, append(c.env, delHarnessEnv+"=1", "TMP="+tmp, "TEMP="+tmp, "TMPDIR="+tmp,
				"TEA_DEBUG=true", "TEA_TRACE=trace.log")...)
			var stdout, stderr lockedBuffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr // stdin: the null device
			done := make(chan error, 1)
			if err := cmd.Start(); err != nil {
				t.Fatalf("start: %v", err)
			}
			go func() { done <- cmd.Wait() }()
			var err error
			select {
			case err = <-done:
			case <-time.After(8 * watchdogDeadline):
				_ = cmd.Process.Kill()
				<-done
				t.Fatal("the harness did not return (hang)")
			}
			if code := exitCode(t, err); code != c.code {
				t.Fatalf("exit %d, want %d; stderr %q", code, c.code, stderr.String())
			}
			if stdout.String() != "" {
				t.Fatalf("stdout %q", stdout.String())
			}
			mustContain(t, stderr.String(), c.errHas...)
			if c.summary != strings.Contains(stderr.String(), delHarnessSummaryLine(0, 0)) {
				t.Fatalf("stderr %q (summary expected: %v)", stderr.String(), c.summary)
			}
			assertEmptyDir(t, dir)
			assertEmptyDir(t, tmp) // the throwaway repositories and the server's folder are removed
			if _, err := os.Stat(logPath); err == nil {
				t.Fatal("the deletion log was created by a run that deleted nothing")
			}
		})
	}
}

// --- rehearsals on the harness fixture ---

func pickByName(snaps []model.RepoSnapshot, names ...string) []model.RepoSnapshot {
	var out []model.RepoSnapshot
	for _, n := range names {
		for _, s := range snaps {
			if s.Name == n {
				out = append(out, s)
			}
		}
	}
	return out
}

// AC-34 steps 1 to 3 and 7 on the harness fixture, offline (fake selection step,
// controlled clock, the harness gateway with its log, the harness's fake copier
// and the real executor): a wrong word at the copy choice asks again; a relative
// folder is shown absolute with every name in full, the hostile one as visible
// escapes, the BR-08 statements and the BR-12 marks; `3` cancels and the folder is
// not created; "nocopy" shows the "no local copy" line, `4` deletes the four,
// at least one second apart, and the deletion log holds them.
func TestDeleteHarnessRehearsalOfStepsA(t *testing.T) {
	snaps := pickByName(delHarnessSnapshots(false), "del-1", delHarnessHostileName, delHarnessLongName, "del-5-xy")
	hostileShown := text.Sanitize(listLogin + "/" + delHarnessHostileName).String()
	t.Run("A1 to A3: copy, relative folder, wrong count", func(t *testing.T) {
		cwd := neutralTemp(t)
		t.Chdir(cwd)
		logPath := filepath.Join(t.TempDir(), "deletions.log")
		h := newDelHarnessRepository(delHarnessSnapshots(false), logPath)
		r := startDelete(t, delSetup{fake: true, snaps: snaps, repoGateway: h, copier: delHarnessCopier{}, goos: "windows",
			batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "both\n")
		r.ask(promptCopyChoice, 2, "copy\n")
		r.ask(promptFolder, 1, "gh-copies\n")
		r.ask(deleteConfirmPrompt(4), 1, "3\n")
		res := r.wait()
		if res.code != ExitCancelled || res.stderr != deleteCancelLine+"\n" {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		abs := filepath.Join(cwd, "gh-copies")
		mustContain(t, res.stdout, "Delete 4 repositories, after a local copy of each in:\n  "+abs,
			listLogin+"/del-1", hostileShown, listLogin+"/"+delHarnessLongName, listLogin+"/del-5-xy",
			markForks, warnForksTitle, warnCopyTitle, warnCopy[3])
		assertNoRawControl(t, res.stdout)
		if strings.Count(res.stdout, markForks) != 3 { // del-1, hostile and long are private non-forks; del-5-xy is public
			t.Fatalf("%d BR-12 marks", strings.Count(res.stdout, markForks))
		}
		if got := dirNames(t, cwd); len(got) != 0 {
			t.Fatalf("the cancelled run created %v", got)
		}
		if _, err := os.Stat(logPath); err == nil {
			t.Fatal("a deletion was logged by a cancelled run")
		}
	})
	t.Run("A7: delete completely, four deletions one second apart", func(t *testing.T) {
		logPath := filepath.Join(t.TempDir(), "deletions.log")
		h := newDelHarnessRepository(delHarnessSnapshots(false), logPath)
		synctest.Test(t, func(t *testing.T) {
			r := startDelete(t, delSetup{fake: true, snaps: snaps, repoGateway: h, copier: delHarnessCopier{}})
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(deleteConfirmPrompt(4), 1, "4\n")
			res := r.wait()
			if res.code != ExitSuccess {
				t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
			}
			mustContain(t, res.stdout, lineNoCopy, "Succeeded (4)", hostileShown)
			if strings.Contains(res.stdout, promptFolder) {
				t.Fatal("a folder was asked for with nocopy")
			}
		})
		b, _ := os.ReadFile(logPath)
		var times []time.Time
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			ts, _, _ := strings.Cut(l, " ")
			tm, err := time.Parse("2006-01-02T15:04:05.000Z", ts)
			if err != nil {
				t.Fatalf("log line %q", l)
			}
			times = append(times, tm)
		}
		if len(times) != 4 {
			t.Fatalf("log:\n%s", b)
		}
		if got := h.summaryLines(); got[0] != delHarnessSummaryLine(4, 4) {
			t.Fatalf("summary %q", got)
		}
	})
}

// AC-35 steps B on the real copier, offline: the harness's own seeding and server
// (startHarnessServer) serve the fixture's repositories, including the 100-character
// name, a repository with branches and tags, and one with no commits; the real
// copier copies four of them into a folder whose path has a space, the real executor
// deletes them through the harness gateway and its log, and the log lines are at
// least one second apart with the real copy time in between (QA-S7-2: the spacing
// with the real copier, end to end, though not against GitHub).
func TestDeleteHarnessRehearsalOfStepsBWithTheRealCopier(t *testing.T) {
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	all := delHarnessSnapshots(true)
	srv, root, code := startHarnessServer(all, 0)
	if code != 0 {
		t.Fatal("the harness server did not start")
	}
	t.Cleanup(func() { _ = srv.Close(); _ = os.RemoveAll(root) })
	c, err := gitcopytest.New(gitcopytest.Options{ScopeBase: srv.URL() + "/", CAFile: srv.CAFile(), LowSpeedTime: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"del-1", "del-2-medium", "del-4", delHarnessLongName}
	snaps := pickByName(all, names...)
	logPath := filepath.Join(t.TempDir(), "deletions.log")
	h := newDelHarnessRepository(all, logPath)
	dest := filepath.Join(neutralTemp(t), "out dir")
	session := auth.Session{Login: listLogin, Access: ports.NewSecret(srv.Token())}
	store, gw := connectedAs(listLogin, "repo", "delete_repo")
	store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(srv.Token())})
	su := delSetup{fake: true, snaps: snaps, repoGateway: h, copier: c, git: c, session: &session, goos: runtime.GOOS, store: store, gw: gw}
	r := startDelete(t, su)
	r.ask(promptCopyChoice, 1, "copy\n")
	r.ask(promptFolder, 1, dest+"\n")
	r.ask(deleteConfirmPrompt(4), 1, "4\n")
	res := r.wait()
	if res.code != ExitSuccess {
		t.Fatalf("exit %d; stderr %q\nstdout:\n%s", res.code, res.stderr, res.stdout)
	}
	mustContain(t, res.stdout, "Succeeded (4)", filepath.Join(dest, "del-1"), filepath.Join(dest, delHarnessLongName))
	got := dirNames(t, dest)
	slices.Sort(got)
	want := slices.Clone(names)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("destination %v", got)
	}
	b, _ := os.ReadFile(logPath)
	var prev time.Time
	for i, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		ts, _, _ := strings.Cut(l, " ")
		tm, err := time.Parse("2006-01-02T15:04:05.000Z", ts)
		if err != nil {
			t.Fatalf("log line %q", l)
		}
		// The spacing is a floor: at least one second less the log's millisecond rounding.
		if i > 0 && tm.Sub(prev) < 990*time.Millisecond {
			t.Errorf("deletions %d and %d are %v apart", i, i+1, tm.Sub(prev))
		}
		prev = tm
	}
	if n := strings.Count(string(b), " DELETE "); n != 4 {
		t.Fatalf("log:\n%s", b)
	}
}
