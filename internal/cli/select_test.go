package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// UC-03 slice 4: "repops select" and the hand-off (plan §4, §7.1, §10).
// Plan §8.2 C (CLI end-to-end), F (fake caller) and R (review aid) rows of
// AC-01, 03, 09, 11, 12, 13, 15-19, 22-24, 28. Every test enters through
// the dispatcher with fakes only at the ports (selectcli_harness_test.go);
// the cross-cutting checks of AC-15, AC-19, AC-20 and AC-22 run on every
// run (cliRun.wait).

const msgCancelLine = "repops select: " + msgSelectCancelled + "\n"

// selectF3 is fixture F3 with raw text in a description (AC-09 "raw").
func selectF3() []model.RepoSnapshot {
	f := viewF3()
	f[2].Description = "raw\ttext \u202e"
	return f
}

// AC-01 (C part): through the dispatcher, the first display shows Alpha,
// beta, gamma, none selected, counter 0, cursor on Alpha; the gateway
// recorded only the guard and the listing (the port has no write method).
func TestSelectFirstDisplay(t *testing.T) {
	store, gw := listedAs(selectF3())
	r := selectCmd(t, store, gw, selectSetup{})
	r.displayed()
	s := r.probe()
	if !slices.Equal(s.visible, []string{"Alpha", "beta", "gamma"}) || len(s.selected) != 0 ||
		s.counts.Selected != 0 || s.cursor != "Alpha" {
		t.Fatalf("visible %v, selected %v, count %d, cursor %q", s.visible, s.selected, s.counts.Selected, s.cursor)
	}
	if c := counterLine(s.view); c != "0 selected of 3" {
		t.Fatalf("counter = %q", c)
	}
	var methods []string
	for _, c := range gw.Calls {
		methods = append(methods, c.Method)
	}
	if !slices.Equal(methods, []string{testfakes.MethodGetUser, testfakes.MethodListOwned}) {
		t.Fatalf("requests = %v, want the guard and one listing page", methods)
	}
	r.send(keyCtrlC)
	if res := r.wait(); res.code != ExitCancelled {
		t.Fatalf("exit %d", res.code)
	}
}

// AC-03 (F part): two entries with the same name and distinct identifiers;
// toggling the first and continuing hands off only the first identifier.
func TestSelectSameNameByID(t *testing.T) {
	store, gw := listedAs([]model.RepoSnapshot{viewSnap(7, "twin"), viewSnap(3, "twin")})
	r := fakeSelect(t, store, gw, selectSetup{})
	r.displayed()
	r.send(keySpace)
	if s := r.probe(); s.counts.Selected != 1 {
		t.Fatalf("%d selected, want 1", s.counts.Selected)
	}
	r.send(keyEnter)
	res := r.wait()
	f := r.caller
	if res.code != ExitSuccess || !f.ok || f.calls != 1 {
		t.Fatalf("exit %d, ok %v, calls %d", res.code, f.ok, f.calls)
	}
	// The listing orders equal names by ID (UC-02 A-6): ID 3 is first.
	items := f.got.Set.Items()
	if len(items) != 1 || items[0].ID != 3 {
		t.Fatalf("received %v, want only ID 3", items)
	}
	if res.stdout != "" {
		t.Fatalf("the fake caller printed the set: %q", res.stdout)
	}
}

// AC-09 (F part), S-2, P-6: the caller receives exactly the selected items
// in display order (not toggle order), hidden-but-selected included, with
// the fixture's identifier, owner, name and raw field values; toggled-off
// entries are excluded; the set is received once with this run's guard
// session; no request after the view opened (cliRun.wait).
func TestSelectHandOff(t *testing.T) {
	t.Run("gamma then Alpha, filter bet, continue", func(t *testing.T) {
		fixture := selectF3()
		store, gw := listedAs(fixture)
		r := fakeSelect(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keyDown, keyDown, keySpace, keyHome, keySpace)
		r.send(typed("bet")...)
		if s := r.probe(); s.counts.Selected != 2 || s.counts.Hidden != 2 || !slices.Equal(s.visible, []string{"beta"}) {
			t.Fatalf("selected %d, hidden %d, visible %v", s.counts.Selected, s.counts.Hidden, s.visible)
		}
		r.send(keyEnter)
		res := r.wait()
		f := r.caller
		if res.code != ExitSuccess || !f.ok || f.calls != 1 {
			t.Fatalf("exit %d, ok %v, calls %d; stderr:\n%s", res.code, f.ok, f.calls, res.stderr)
		}
		items := f.got.Set.Items()
		want := []model.RepoSnapshot{fixture[0], fixture[2]}
		if len(items) != 2 {
			t.Fatalf("received %d items, want 2", len(items))
		}
		for i := range want {
			g, w := items[i], want[i]
			if g.ID != w.ID || g.Owner != w.Owner || g.Name != w.Name || g.Visibility != w.Visibility ||
				g.Description != w.Description || !g.PushedAt.Equal(w.PushedAt) || g.IsFork != w.IsFork ||
				g.IsArchived != w.IsArchived || g.HasReadme != w.HasReadme {
				t.Fatalf("item %d = %+v, want %+v", i, g, w)
			}
		}
		if items[1].Description != "raw\ttext \u202e" {
			t.Fatal("the description was not handed off as raw text")
		}
		if f.got.Session.Login != listLogin || f.got.Session.Access.Reveal() != sentinelAccess {
			t.Fatal("the guard session of this run was not handed off")
		}
		if r.callsAtDisplay != len(gw.Calls) {
			t.Fatal("a request was sent after the view opened")
		}
	})
	t.Run("Alpha on then off, beta on", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := fakeSelect(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keySpace, keySpace, keyDown, keySpace, keyEnter)
		res := r.wait()
		items := r.caller.got.Set.Items()
		if res.code != ExitSuccess || !r.caller.ok || len(items) != 1 || items[0].ID != 102 {
			t.Fatalf("exit %d, ok %v, items %v; want only beta", res.code, r.caller.ok, items)
		}
	})
}

// AC-11 (F part): continue with 0 selected, with and without a filter,
// shows the message and keeps the view open; the caller has received
// nothing and the command has not returned. Latch race (b): Enter, Esc and
// Space back to back hand off the set as it was at Enter.
func TestSelectEmptySelectionStays(t *testing.T) {
	for _, filter := range []string{"", "a"} {
		t.Run(fmt.Sprintf("filter %q", filter), func(t *testing.T) {
			store, gw := listedAs(selectF3())
			r := fakeSelect(t, store, gw, selectSetup{})
			r.displayed()
			r.send(typed(filter)...)
			r.send(keyEnter)
			if s := r.probe(); !s.emptyMsg || s.ending != endingPending {
				t.Fatalf("message %v, ending %v", s.emptyMsg, s.ending)
			}
			r.stillRunning()
			if r.caller.calls != 0 || r.log.text("stdout") != "" {
				t.Fatal("something was received or printed")
			}
			r.send(keyCtrlC)
			res := r.wait()
			if res.code != ExitCancelled || r.caller.ok || r.caller.calls != 1 || r.caller.got.Set.Len() != 0 {
				t.Fatalf("exit %d, ok %v, items %d", res.code, r.caller.ok, r.caller.got.Set.Len())
			}
		})
	}
	t.Run("enter, esc, space back to back", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := fakeSelect(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keySpace)
		r.probe()
		r.send(keyEnter, keyEsc, keyDown, keySpace)
		res := r.wait()
		items := r.caller.got.Set.Items()
		if res.code != ExitSuccess || !r.caller.ok || len(items) != 1 || items[0].ID != 301 {
			t.Fatalf("exit %d, ok %v, items %v; want Alpha only", res.code, r.caller.ok, items)
		}
	})
}

// AC-12 (C part), S-1, A-4: after continue, stdout lists the selected names
// in display order, an empty line and the count; no identifier; exit 0;
// nothing on stderr. One selected: "1 repository selected". A 100-character
// name at 80 columns is printed complete, without a truncation mark.
func TestSelectPrintsTheSet(t *testing.T) {
	t.Run("gamma and Alpha", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keyDown, keyDown, keySpace, keyHome, keySpace, keyEnter)
		res := r.wait()
		if res.code != ExitSuccess || res.stderr != "" {
			t.Fatalf("exit %d, stderr:\n%s", res.code, res.stderr)
		}
		if res.stdout != "Alpha\ngamma\n\n2 repositories selected\n" {
			t.Fatalf("stdout = %q", res.stdout)
		}
		for _, id := range []string{"301", "203", "102"} {
			if strings.Contains(res.stdout, id) {
				t.Fatalf("identifier %s printed", id)
			}
		}
	})
	t.Run("one selected", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keyDown, keySpace, keyEnter)
		res := r.wait()
		names, count := printedNames(t, res.stdout)
		if res.code != ExitSuccess || !slices.Equal(names, []string{"beta"}) || count != "1 repository selected" {
			t.Fatalf("exit %d, stdout %q", res.code, res.stdout)
		}
	})
	t.Run("100-character name at 80 columns", func(t *testing.T) {
		long := strings.Repeat("n", 99) + "z"
		store, gw := listedAs([]model.RepoSnapshot{viewSnap(1, "a"), viewSnap(2, long)})
		r := selectCmd(t, store, gw, selectSetup{w: 80, h: 24})
		r.displayed()
		if s := r.probe(); !strings.Contains(s.view, truncationMark) {
			t.Fatal("the view did not clip the long name: the case under test did not happen")
		}
		r.send(keyDown, keySpace, keyEnter)
		res := r.wait()
		names, _ := printedNames(t, res.stdout)
		if res.code != ExitSuccess || !slices.Equal(names, []string{long}) || strings.Contains(res.stdout, truncationMark) {
			t.Fatalf("exit %d, stdout %q", res.code, res.stdout)
		}
	})
}

// AC-13 (C and F parts): Esc with 2 selected and an empty filter: view
// closed, cancel message on stderr, nothing on stdout, exit 4, the caller
// receives no set. With a filter the first Esc clears it and the second
// cancels.
func TestSelectEscCancels(t *testing.T) {
	t.Run("command, empty filter", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keySpace, keyDown, keySpace)
		if s := r.probe(); s.counts.Selected != 2 {
			t.Fatalf("%d selected", s.counts.Selected)
		}
		r.send(keyEsc)
		res := r.wait()
		if res.code != ExitCancelled || res.stdout != "" || res.stderr != msgCancelLine {
			t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
		}
	})
	t.Run("fake caller, active filter", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := fakeSelect(t, store, gw, selectSetup{})
		r.displayed()
		r.send(keySpace, keyDown, keySpace)
		r.send(typed("a")...)
		r.send(keyEsc)
		if s := r.probe(); s.filter != "" || s.counts.Selected != 2 || s.ending != endingPending {
			t.Fatalf("first Esc: filter %q, selected %d, ending %v", s.filter, s.counts.Selected, s.ending)
		}
		r.send(keyEsc)
		res := r.wait()
		f := r.caller
		if res.code != ExitCancelled || f.ok || f.code != ExitCancelled || f.got.Set.Len() != 0 || res.stdout != "" {
			t.Fatalf("exit %d, ok %v, items %d, stdout %q", res.code, f.ok, f.got.Set.Len(), res.stdout)
		}
		if res.stderr != "repops "+fakeSelectName+": "+msgSelectCancelled+"\n" {
			t.Fatalf("stderr = %q", res.stderr)
		}
	})
}

// changeScenario is one §4.6 ending or §4.7 outcome for AC-15.
type changeScenario struct {
	name      string
	setup     func(store *testfakes.Store, gw *testfakes.Gateway, su *selectSetup, cancel context.CancelFunc)
	act       func(r *cliRun, cancel context.CancelFunc) // nil: the view never opens
	code      int
	refreshed bool
	stderr    string // a part the stderr must contain ("" when it must be empty)
}

func changeScenarios() []changeScenario {
	noop := func(*testfakes.Store, *testfakes.Gateway, *selectSetup, context.CancelFunc) {}
	return []changeScenario{
		{"continue", noop, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, keyEnter) }, ExitSuccess, false, ""},
		{"esc", noop, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, keyEsc) }, ExitCancelled, false, msgSelectCancelled},
		{"ctrl+c key", noop, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, keyCtrlC) }, ExitCancelled, false, msgSelectCancelled},
		{"raw ctrl+c byte", noop, func(r *cliRun, _ context.CancelFunc) { r.write(" \x03") }, ExitCancelled, false, msgSelectCancelled},
		{"signal after the first display", noop, func(r *cliRun, cancel context.CancelFunc) {
			r.send(keySpace)
			r.probe()
			cancel()
		}, ExitCancelled, false, msgSelectCancelled},
		{"InterruptMsg", noop, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, tea.InterruptMsg{}) }, ExitCancelled, false, msgSelectCancelled},
		{"terminal read error", noop, func(r *cliRun, _ context.CancelFunc) {
			r.send(keySpace)
			r.probe()
			r.in.CloseWithError(errors.New("read failed " + sentinelAccess))
		}, ExitFailure, false, msgSelectTerminalFail},
		{"input EOF", noop, func(r *cliRun, _ context.CancelFunc) {
			r.probe()
			r.in.Close()
		}, ExitFailure, false, msgSelectTerminalFail},
		{"crash in Update", func(_ *testfakes.Store, _ *testfakes.Gateway, su *selectSetup, _ context.CancelFunc) {
			su.cfg = crashHooks(nil, nil)
		}, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, panicMsg{}) }, ExitFailure, false, crashMessage},
		{"crash in a background command", func(_ *testfakes.Store, _ *testfakes.Gateway, su *selectSetup, _ context.CancelFunc) {
			su.cfg = crashHooks(nil, nil)
		}, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, panicCmdMsg{}) }, ExitFailure, false, crashMessage},
		{"interrupt after the listing, before the view", func(_ *testfakes.Store, gw *testfakes.Gateway, _ *selectSetup, cancel context.CancelFunc) {
			gw.OnCall = func(_ context.Context, m string) error {
				if m == testfakes.MethodListOwned {
					cancel()
				}
				return nil
			}
		}, nil, ExitFailure, false, msgSelectNotStarted},
		{"interrupt before the first View", func(_ *testfakes.Store, _ *testfakes.Gateway, su *selectSetup, cancel context.CancelFunc) {
			su.cfg = func(c *viewTestConfig) { c.onInit = cancel }
		}, nil, ExitFailure, false, msgSelectNotStarted},
		{"empty account", func(_ *testfakes.Store, gw *testfakes.Gateway, _ *selectSetup, _ context.CancelFunc) {
			gw.Listings = listPages(0, 0)
		}, nil, ExitSuccess, false, ""},
		{"no credential", func(store *testfakes.Store, _ *testfakes.Gateway, _ *selectSetup, _ context.CancelFunc) {
			_ = store.DeleteAll()
			store.DeleteAllCalls = 0
		}, nil, ExitFailure, false, "not connected to GitHub"},
		{"listing fails on page 2", func(_ *testfakes.Store, gw *testfakes.Gateway, _ *selectSetup, _ context.CancelFunc) {
			gw.Listings = listPages(150, 50, 50, 50)
			gw.Listings[1] = testfakes.ListingReply{Err: &ports.UnexpectedError{Step: ports.StepListing, Status: 500}}
		}, nil, ExitFailure, false, msgNoListWanted},
		{"not a terminal", func(_ *testfakes.Store, _ *testfakes.Gateway, su *selectSetup, _ context.CancelFunc) {
			su.noOutTerm = true
		}, nil, ExitFailure, false, msgSelectNeedsTerminal},
		{"refreshed, then continue", func(store *testfakes.Store, gw *testfakes.Gateway, _ *selectSetup, _ context.CancelFunc) {
			store.Put(testfakes.StoreAccount, expiringEntry(listLogin, time.Minute))
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
		}, func(r *cliRun, _ context.CancelFunc) { r.send(keySpace, keyEnter) }, ExitSuccess, true, ""},
	}
}

// dirNames lists a directory's entries.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range des {
		out = append(out, d.Name())
	}
	return out
}

// AC-15 (C part), AC-22, A-6, spec §4.11: for every §4.6 ending and §4.7
// outcome: only guard and listing requests, none after the view opened;
// no file or folder created in the working directory or the temporary
// directory, with TEA_DEBUG=true and TEA_TRACE and UV_DEBUG pointing into
// the temporary directory; the credential store written only when the
// guard refreshed the credential; no sentinel token or panic value in any
// output (cliRun.wait).
func TestSelectChangesNothing(t *testing.T) {
	for _, sc := range changeScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			work, tmp := t.TempDir(), t.TempDir()
			t.Chdir(work)
			for _, k := range []string{"TMP", "TEMP", "TMPDIR"} {
				t.Setenv(k, tmp)
			}
			t.Setenv("TEA_DEBUG", "true")
			t.Setenv("TEA_TRACE", filepath.Join(tmp, "trace.log"))
			t.Setenv("UV_DEBUG", filepath.Join(tmp, "uv.log"))
			before := [2][]string{dirNames(t, work), dirNames(t, tmp)}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store, gw := listedAs(selectF3())
			su := selectSetup{ctx: ctx}
			sc.setup(store, gw, &su, cancel)
			r := selectCmd(t, store, gw, su)
			if sc.act != nil {
				r.displayed()
				sc.act(r, cancel)
			}
			res := r.wait()
			if res.code != sc.code {
				t.Fatalf("exit %d, want %d; stderr:\n%s", res.code, sc.code, res.stderr)
			}
			if sc.stderr == "" && res.stderr != "" || !strings.Contains(res.stderr, sc.stderr) {
				t.Fatalf("stderr = %q, want it to contain %q", res.stderr, sc.stderr)
			}
			if sc.act == nil && sc.name != "interrupt before the first View" && res.started {
				t.Fatal("the runner was invoked")
			}
			if sc.code != ExitSuccess && res.stdout != "" {
				t.Fatalf("stdout = %q, want empty", res.stdout)
			}
			after := [2][]string{dirNames(t, work), dirNames(t, tmp)}
			if !slices.Equal(before[0], after[0]) || !slices.Equal(before[1], after[1]) {
				t.Fatalf("files created: working directory %v -> %v, temporary %v -> %v", before[0], after[0], before[1], after[1])
			}
			wantSaves := 0
			if sc.refreshed {
				wantSaves = 1
			}
			if store.SaveCalls != wantSaves || store.DeleteAllCalls != 0 {
				t.Fatalf("store saves %d, deletes %d; want %d, 0", store.SaveCalls, store.DeleteAllCalls, wantSaves)
			}
		})
	}
}

// AC-16 (C part), A-5: an empty account prints "no repositories found" and
// exits 0; the runner is never invoked and the view output receives zero
// bytes (cliRun.wait).
func TestSelectEmptyAccount(t *testing.T) {
	store, gw := connectedAs(listLogin, "repo")
	gw.Listings = listPages(0, 0)
	r := selectCmd(t, store, gw, selectSetup{})
	res := r.wait()
	if res.code != ExitSuccess || res.stdout != "no repositories found\n" || res.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
	}
	if res.started || len(res.view) != 0 {
		t.Fatalf("runner started %v, view bytes %d", res.started, len(res.view))
	}
}

// AC-17 (C part): every guard and listing failure shows the UC-02 message,
// no entry, the view never opens, exit 1.
func TestSelectListingFailures(t *testing.T) {
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name  string
		setup func(store *testfakes.Store, gw *testfakes.Gateway, cancel context.CancelFunc)
		want  []string
	}{
		{"no stored credential", func(store *testfakes.Store, _ *testfakes.Gateway, _ context.CancelFunc) {
			_ = store.DeleteAll()
		}, []string{"repops select: not connected to GitHub", `Run "repops login" to connect.`}},
		{"credential rejected at GET /user", func(_ *testfakes.Store, gw *testfakes.Gateway, _ context.CancelFunc) {
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
		}, []string{"repops select: GitHub rejected the stored credential", msgConnectAgain}},
		{"rate limit at GET /user", func(_ *testfakes.Store, gw *testfakes.Gateway, _ context.CancelFunc) {
			gw.Users = []testfakes.UserReply{{Err: &ports.RateLimitError{Step: ports.StepValidation, ResetAt: reset}}}
		}, []string{"repops select: ", "rate limit reached", "resets at 2027-01-15T08:00:00Z", msgAfterReset}},
		{"no repo permission", func(_ *testfakes.Store, gw *testfakes.Gateway, _ context.CancelFunc) {
			gw.Users = []testfakes.UserReply{user(listLogin, "gist")}
		}, []string{"repops select: insufficient permission", `"repo" permission`}},
		{"page 2 fails with 500", func(_ *testfakes.Store, gw *testfakes.Gateway, _ context.CancelFunc) {
			gw.Listings[1] = testfakes.ListingReply{Err: &ports.UnexpectedError{Step: ports.StepListing, Status: 500}}
		}, []string{"repops select: unexpected response from GitHub during the repository listing (HTTP 500).",
			"repops select: " + msgNoListWanted, "Try again later."}},
		{"interrupt while page 2 is pending", func(_ *testfakes.Store, gw *testfakes.Gateway, cancel context.CancelFunc) {
			pages := 0
			gw.OnCall = func(ctx context.Context, m string) error {
				if m != testfakes.MethodListOwned {
					return nil
				}
				if pages++; pages < 2 {
					return nil
				}
				cancel()
				<-ctx.Done()
				return ctx.Err()
			}
		}, []string{"repops select: Interrupted before the listing was complete.", "repops select: " + msgNoListWanted}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store, gw := connectedAs(listLogin, "repo")
			gw.Listings = listPages(150, 50, 50, 50)
			c.setup(store, gw, cancel)
			r := selectCmd(t, store, gw, selectSetup{ctx: ctx})
			res := r.wait()
			if res.code != ExitFailure || res.stdout != "" || res.started || len(res.view) != 0 {
				t.Fatalf("exit %d, stdout %q, runner started %v, view bytes %d", res.code, res.stdout, res.started, len(res.view))
			}
			mustContain(t, res.stderr, c.want...)
			if strings.Contains(res.stderr, "repo-0001") {
				t.Fatal("an entry was shown")
			}
			for _, line := range strings.Split(strings.TrimSuffix(res.stderr, "\n"), "\n") {
				if !strings.HasPrefix(line, "repops select: ") {
					t.Fatalf("stderr line without the command prefix: %q", line)
				}
			}
		})
	}
}

// AC-18 (C part), S-9: with stdin or stdout not a terminal, RepOps writes
// the message on stderr and exits 1 before the guard: the credential store
// is not read, no request is sent, no input is read, the view never opens.
// Help and usage errors work without a terminal.
func TestSelectNeedsATerminal(t *testing.T) {
	for name, su := range map[string]selectSetup{
		"stdin not a terminal":  {noInTerm: true},
		"stdout not a terminal": {noOutTerm: true},
		"neither is a terminal": {noInTerm: true, noOutTerm: true},
	} {
		t.Run(name, func(t *testing.T) {
			store, gw := listedAs(selectF3())
			r := selectCmd(t, store, gw, su)
			res := r.wait()
			if res.code != ExitFailure || res.stdout != "" || res.started || len(res.view) != 0 {
				t.Fatalf("exit %d, stdout %q, runner started %v, view bytes %d", res.code, res.stdout, res.started, len(res.view))
			}
			want := "repops select: " + msgSelectNeedsTerminal + "\nrepops select: " + msgSelectWhereToRun + "\n"
			if res.stderr != want {
				t.Fatalf("stderr = %q", res.stderr)
			}
			mustContain(t, res.stderr, "interactive terminal", "no non-interactive mode", "Windows Terminal, PowerShell, cmd")
			if store.LoadCalls != 0 || len(gw.Calls) != 0 || r.reads.Load() != 0 {
				t.Fatalf("store reads %d, requests %d, input reads %d; want 0", store.LoadCalls, len(gw.Calls), r.reads.Load())
			}
		})
	}
	t.Run("zero Terminal in Deps", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		var out, errOut strings.Builder
		code := Run(context.Background(), []string{"select"}, &out, &errOut, Deps{Store: store, Gateway: gw, GOOS: "windows"})
		if code != ExitFailure || !strings.Contains(errOut.String(), msgSelectNeedsTerminal) || store.LoadCalls != 0 {
			t.Fatalf("exit %d, stderr %q, store reads %d", code, errOut.String(), store.LoadCalls)
		}
	})
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"help", "select"}, ExitSuccess},
		{[]string{"select", "-h"}, ExitSuccess},
		{[]string{"select", "--help"}, ExitSuccess},
		{[]string{"select", "x"}, ExitUsage},
		{[]string{"select", "--x"}, ExitUsage},
	} {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			store, gw := listedAs(selectF3())
			r := startSelect(t, store, gw, selectSetup{noInTerm: true}, c.args...)
			res := r.wait()
			if res.code != c.code || store.LoadCalls != 0 || len(gw.Calls) != 0 || res.started {
				t.Fatalf("exit %d, store reads %d, requests %d, runner %v", res.code, store.LoadCalls, len(gw.Calls), res.started)
			}
			if c.code == ExitSuccess {
				if res.stderr != "" || !strings.HasPrefix(res.stdout, "Usage:\n  repops select\n") {
					t.Fatalf("stdout %q, stderr %q", res.stdout, res.stderr)
				}
			} else {
				if res.stdout != "" {
					t.Fatalf("stdout %q", res.stdout)
				}
				mustContain(t, res.stderr, "repops select: ", "Usage:\n  repops select")
			}
		})
	}
}

// P-1, plan §4: the command is listed in the top-level help, and its help
// says what it does, that it needs a terminal and changes nothing.
func TestSelectHelp(t *testing.T) {
	_, top, _ := runCLI(t, defaultCommands(testDeps()), "help")
	// The name column is as wide as the longest command name, "visibility" (UC-04 plan §3.1).
	mustContain(t, top, "select     Choose repositories interactively and print their names")
	_, help, _ := runCLI(t, defaultCommands(testDeps()), "help", "select")
	mustContain(t, help, "Usage:\n  repops select\n", "Nothing is changed on GitHub", "interactive terminal",
		`"repops list"`, "Ctrl+C", "Esc", `"repo" permission`)
}

// AC-19 (C part), NFR-08: the printed set of hostile names holds visible
// escapes only (no raw control or format rune, cliRun.wait), one name per
// line, each the sanitized full name.
func TestSelectPrintsHostileNamesEscaped(t *testing.T) {
	fixture := hostileFixture()
	store, gw := listedAs(fixture)
	r := selectCmd(t, store, gw, selectSetup{})
	r.displayed()
	for range fixture {
		r.send(keySpace, keyDown)
	}
	if s := r.probe(); s.counts.Selected != len(fixture) {
		t.Fatalf("%d selected, want %d", s.counts.Selected, len(fixture))
	}
	r.send(keyEnter)
	res := r.wait()
	names, count := printedNames(t, res.stdout)
	if res.code != ExitSuccess || count != fmt.Sprintf("%d repositories selected", len(fixture)) {
		t.Fatalf("exit %d, count %q", res.code, count)
	}
	var want []string
	for _, f := range fixture {
		want = append(want, text.Sanitize(f.Name).String())
	}
	slices.Sort(want)
	got := slices.Clone(names)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("printed names %q, want %q", got, want)
	}
	mustContain(t, res.stdout, `\x1b`, `\u202e`, `\r`)
}

// AC-28 (C part), S-4, QA-P3-13, QA-P3-21.
func TestSelectInterruptBoundaries(t *testing.T) {
	t.Run("after the last page, before the view", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		store, gw := listedAs(selectF3())
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodListOwned {
				cancel() // the page is still returned: the listing completes
			}
			return nil
		}
		r := selectCmd(t, store, gw, selectSetup{ctx: ctx})
		res := r.wait()
		if res.code != ExitFailure || res.started || res.stdout != "" {
			t.Fatalf("exit %d, runner started %v, stdout %q", res.code, res.started, res.stdout)
		}
		if res.stderr != "repops select: "+msgSelectNotStarted+"\nrepops select: "+msgRunAgain+"\n" {
			t.Fatalf("stderr = %q", res.stderr)
		}
	})
	t.Run("inside the runner, before the first View", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{ctx: ctx, cfg: func(c *viewTestConfig) { c.onInit = cancel }})
		res := r.wait()
		if res.code != ExitFailure || !res.started || res.stdout != "" {
			t.Fatalf("exit %d, runner started %v, stdout %q", res.code, res.started, res.stdout)
		}
		mustContain(t, res.stderr, msgSelectNotStarted)
	})
	t.Run("while the set is printed", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{ctx: ctx, cfg: func(c *viewTestConfig) { c.onPrintItem = cancel }})
		r.displayed()
		r.send(keySpace, keyDown, keyDown, keySpace, keyEnter)
		res := r.wait()
		if ctx.Err() == nil {
			t.Fatal("the context was not cancelled: the case under test did not happen")
		}
		if res.code != ExitSuccess || res.stdout != "Alpha\ngamma\n\n2 repositories selected\n" || res.stderr != "" {
			t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
		}
	})
	t.Run("crash while the set is built", func(t *testing.T) {
		store, gw := listedAs(selectF3())
		r := selectCmd(t, store, gw, selectSetup{cfg: func(c *viewTestConfig) {
			c.onPrintItem = func() { panic(sentinel) }
		}})
		r.displayed()
		r.send(keySpace, keyDown, keySpace, keyEnter)
		res := r.wait()
		if res.code != ExitFailure || res.stdout != "" || res.stderr != crashMessage+"\n" {
			t.Fatalf("exit %d, stdout %q, stderr %q", res.code, res.stdout, res.stderr)
		}
	})
}

// QA-V47: a duplicate identifier (unreachable: the listing refuses it,
// UC-02 S-12) is an internal-error ending, never a view.
func TestNewSelectionDuplicateIDIsInternalError(t *testing.T) {
	var errOut strings.Builder
	sel, ok := newSelection([]model.RepoSnapshot{viewSnap(1, "a"), viewSnap(1, "b")}, &errOut)
	if ok || sel != nil || errOut.String() != crashMessage+"\n" {
		t.Fatalf("ok %v, stderr %q", ok, errOut.String())
	}
	if _, ok := newSelection(viewF3(), &errOut); !ok {
		t.Fatal("a valid listing was refused")
	}
}

// AC-23 (review aid), NFR-12, NFR-04: the select messages are English
// (ASCII) sentences; the failures say what to do. The printed-set count
// uses the singular for one.
func TestSelectMessageCatalogue(t *testing.T) {
	for _, m := range []string{msgSelectNeedsTerminal, msgSelectWhereToRun, msgSelectCancelled,
		msgSelectNotStarted, msgSelectTerminalFail, msgSelectTerminalTodo} {
		for _, r := range m {
			if r > unicode.MaxASCII || unicode.IsControl(r) {
				t.Fatalf("%q: non-ASCII or control rune %U", m, r)
			}
		}
		if !strings.HasSuffix(m, ".") {
			t.Fatalf("%q is not a sentence", m)
		}
	}
	for _, todo := range []string{msgSelectWhereToRun, msgSelectTerminalTodo, msgRunAgain} {
		if !strings.HasPrefix(todo, "Run ") {
			t.Fatalf("what to do %q", todo)
		}
	}
	if got := renderSelected([]model.RepoSnapshot{viewSnap(1, "a")}, nil); got != "a\n\n1 repository selected\n" {
		t.Fatalf("one item = %q", got)
	}
	if got := renderSelected(viewF3()[:2], nil); got != "Alpha\nbeta\n\n2 repositories selected\n" {
		t.Fatalf("two items = %q", got)
	}
}

// QA-V63: the whole "repops select" flow through the dispatcher (scrolling,
// filter, resize, printed set) writes only allowlisted sequences under
// every TERM of termMatrix (cliRun.wait checks the stream).
func TestSelectStreamUnderEveryTerm(t *testing.T) {
	for _, term := range termMatrix {
		t.Run(fmt.Sprintf("TERM=%q", term), func(t *testing.T) {
			store, gw := listedAs(append(hostileFixture(), viewMany(60)...))
			r := selectCmd(t, store, gw, selectSetup{term: term, w: 60, h: 12})
			r.displayed()
			frame := func(msgs ...tea.Msg) {
				r.send(msgs...)
				r.probe()
				time.Sleep(30 * time.Millisecond)
			}
			frame(keySpace, keyDown, keySpace)
			frame(keyEnd)
			frame(keyPgUp)
			frame(keyUp)
			frame(keyHome)
			frame(typed("repo-01")...)
			frame(keyCtrlU)
			frame(tea.WindowSizeMsg{Width: 41, Height: 9})
			r.send(keyEnter)
			res := r.wait()
			if res.code != ExitSuccess {
				t.Fatalf("exit %d; stderr:\n%s", res.code, res.stderr)
			}
			if _, count := printedNames(t, res.stdout); count != "2 repositories selected" {
				t.Fatalf("count %q", count)
			}
		})
	}
}
