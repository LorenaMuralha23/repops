package cli

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/gitcopytest"
	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/deletion"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

// UC-05 slice 7, part 2: the dialogue and the call site through the dispatcher
// with the real delete operation (plan §3, §6, §15). Fakes at the ports; the
// real copier is deletereal_test.go. A cancel here is always the test's, so every
// run asserts what the spec says a cancel leaves: no request after the listing,
// no copy, nothing on disk, the store unchanged, no report, exit 4.

// pairListed is alpha and beta of fixture F5 (private and public), both deletable.
func pairListed() []model.RepoSnapshot { return f5Listed()[:2] }

// assertDeleteCancelled checks the cancel of every path before the confirmation.
func assertDeleteCancelled(t *testing.T, r *visRun, res visResult, cp *execfake.Copier) {
	t.Helper()
	if res.code != ExitCancelled {
		t.Fatalf("exit %d, want 4; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
	}
	if res.stderr != deleteCancelLine+"\n" {
		t.Fatalf("stderr %q, want the cancel line", res.stderr)
	}
	if strings.Contains(res.stdout, "succeeded:") || strings.Contains(res.stdout, "Succeeded (") {
		t.Fatalf("a report was printed:\n%s", res.stdout)
	}
	r.noRequestAfterTheListing(cp, 0)
}

// --- the cancels (AC-10, AC-11, AC-13) ---------------------------------------

func TestDeleteEveryCancelSendsNothingAndCreatesNothing(t *testing.T) { // AC-13, AC-11, AC-10, AC-06, AC-07
	long := strings.Repeat("a", 4097)
	spaces := strings.Repeat(" ", 4095)
	two := deleteConfirmPrompt(2)
	cases := []struct {
		name    string
		wantGit int
		script  func(r *visRun, dest string)
	}{
		{"empty copy choice", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "\n") }},
		{"end of input at the copy choice", 0, func(r *visRun, _ string) { r.waitPrompts(promptCopyChoice, 1); r.in.close() }},
		{"empty folder", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "copy\n"); r.ask(promptFolder, 1, "\n") }},
		{"end of input at the folder", 0, func(r *visRun, _ string) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.waitPrompts(promptFolder, 1)
			r.in.close()
		}},
		{"too long folder line", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "copy\n"); r.ask(promptFolder, 1, long+"\n") }},
		{"wrong number, nocopy", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "nocopy\n"); r.ask(two, 1, "3\n") }},
		{"empty confirmation", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "nocopy\n"); r.ask(two, 1, "\n") }},
		{"yes", 0, func(r *visRun, _ string) { r.ask(promptCopyChoice, 1, "nocopy\n"); r.ask(two, 1, "yes\n") }},
		{"end of input at the confirmation", 0, func(r *visRun, _ string) {
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.waitPrompts(two, 1)
			r.in.close()
		}},
		{"too long confirmation line", 0, func(r *visRun, _ string) {
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(two, 1, spaces+"2x\n")
		}},
		{"wrong number, copy, folder to be created", 1, func(r *visRun, dest string) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
			r.ask(two, 1, "5\n")
		}},
		{"end of input at the confirmation, copy", 1, func(r *visRun, dest string) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
			r.waitPrompts(two, 1)
			r.in.close()
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "backups")
			cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
			r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, git: git, batch: noBatch(t)})
			tc.script(r, dest)
			res := r.wait()
			assertDeleteCancelled(t, r, res, cp)
			if got := listNames(t, root); len(got) != 0 {
				t.Fatalf("something was created: %v", got)
			}
			if git.Calls() != tc.wantGit {
				t.Fatalf("%d git checks, want %d", git.Calls(), tc.wantGit)
			}
			if strings.Count(res.stdout, two) > 1 {
				t.Fatal("the confirmation was asked again")
			}
		})
	}
}

// AC-13: a signal at each stage, as production maps it (the context is done).
func TestDeleteSignalAtEveryStageBeforeTheConfirmationIsExit4(t *testing.T) { // AC-13, OQ-1
	two := deleteConfirmPrompt(2)
	states := []struct {
		name           string
		cancelInSelect bool
		prep           func(r *visRun, cancel context.CancelFunc, git *hookGit)
		script         func(r *visRun, dest string, cancel context.CancelFunc)
		wantGit        int
	}{
		{name: "between the view and the copy choice", cancelInSelect: true, script: func(*visRun, string, context.CancelFunc) {}},
		{name: "at the copy choice", script: func(r *visRun, _ string, cancel context.CancelFunc) {
			r.waitPrompts(promptCopyChoice, 1)
			cancel()
		}},
		{name: "at a repeated copy choice", script: func(r *visRun, _ string, cancel context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "oops\n")
			r.waitPrompts(promptCopyChoice, 2)
			cancel()
		}},
		{name: "at the folder prompt", script: func(r *visRun, _ string, cancel context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.waitPrompts(promptFolder, 1)
			cancel()
		}},
		{name: "during the preview output", prep: func(r *visRun, cancel context.CancelFunc, _ *hookGit) {
			r.log.afterWrite = func(int) {
				if strings.Contains(r.log.text(), lineNoCopy) {
					cancel()
				}
			}
		}, script: func(r *visRun, _ string, _ context.CancelFunc) { r.ask(promptCopyChoice, 1, "nocopy\n") }},
		{name: "at the confirmation prompt", script: func(r *visRun, _ string, cancel context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.waitPrompts(two, 1)
			cancel()
		}},
		{name: "during the git check", wantGit: 1, prep: func(_ *visRun, cancel context.CancelFunc, git *hookGit) {
			git.onCall = cancel
		}, script: func(r *visRun, dest string, _ context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
		}},
		{name: "during the git check, which also fails", wantGit: 1, prep: func(_ *visRun, cancel context.CancelFunc, git *hookGit) {
			git.onCall, git.err = cancel, ports.ErrGitMissing
		}, script: func(r *visRun, dest string, _ context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
		}},
		{name: "arriving with the confirmation answer", prep: func(r *visRun, cancel context.CancelFunc, _ *hookGit) {
			var lines atomic.Int32
			r.in.onNewline = func() {
				if lines.Add(1) == 2 {
					cancel()
				}
			}
		}, script: func(r *visRun, _ string, _ context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(two, 1, "2\n")
		}},
		{name: "arriving with the folder answer", prep: func(r *visRun, cancel context.CancelFunc, _ *hookGit) {
			var lines atomic.Int32
			r.in.onNewline = func() {
				if lines.Add(1) == 2 {
					cancel()
				}
			}
		}, script: func(r *visRun, dest string, _ context.CancelFunc) {
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, dest+"\n")
		}},
	}
	for _, st := range states {
		t.Run(st.name, func(t *testing.T) {
			root := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cp, git := &execfake.Copier{}, &hookGit{}
			su := delSetup{ctx: ctx, fake: true, snaps: pairListed(), copier: cp, git: git, batch: noBatch(t)}
			if st.cancelInSelect {
				su.onSelect = cancel
			}
			if st.prep != nil {
				su.prep = func(r *visRun) { st.prep(r, cancel, git) }
			}
			r := startDelete(t, su)
			st.script(r, filepath.Join(root, "backups"), cancel)
			res := r.wait()
			assertDeleteCancelled(t, r, res, cp)
			if got := listNames(t, root); len(got) != 0 {
				t.Fatalf("something was created: %v", got)
			}
			if git.calls != st.wantGit {
				t.Fatalf("%d git checks, want %d", git.calls, st.wantGit)
			}
			if strings.Contains(res.stderr, "git") {
				t.Fatalf("an interrupt was reported as a git problem: %q", res.stderr)
			}
		})
	}
}

// A signal seen only through ctx.Err() with the confirmation answer still cancels:
// without the check after the answer the batch would start.
func TestDeleteSignalSeenOnlyAfterTheAnswerCancels(t *testing.T) { // AC-13, OQ-1
	ctx := newArmedCtx()
	var lines atomic.Int32
	cp := &execfake.Copier{}
	r := startDelete(t, delSetup{ctx: ctx, fake: true, snaps: pairListed(), copier: cp, batch: noBatch(t),
		prep: func(r *visRun) {
			r.in.onNewline = func() {
				if lines.Add(1) == 2 {
					ctx.arm()
				}
			}
		}})
	r.ask(promptCopyChoice, 1, "nocopy\n")
	r.ask(deleteConfirmPrompt(2), 1, "2\n")
	assertDeleteCancelled(t, r, r.wait(), cp)
}

// A terminal that cannot be read is exit 1 (AC-13), nothing changed.
func TestDeleteTerminalReadErrorIsExit1(t *testing.T) { // AC-13
	cp := &execfake.Copier{}
	r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, batch: noBatch(t),
		prep: func(r *visRun) { r.in.readErr = os.ErrClosed }})
	res := r.wait()
	if res.code != ExitFailure {
		t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
	}
	mustContain(t, res.stderr, "repops delete: "+msgDeleteTerminalFail, msgSelectTerminalTodo)
	r.noRequestAfterTheListing(cp, 0)
}

// --- preview through dispatch (AC-10, AC-11, AC-12) ---------------------------

func TestDeletePreviewOfF5ThroughDispatchSendsNothing(t *testing.T) { // AC-10
	t.Run("copy", func(t *testing.T) {
		root := t.TempDir()
		dest := filepath.Join(root, "backups gh")
		cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
		r := startDelete(t, delSetup{fake: true, copier: cp, git: git, batch: func(batchCall) int { return ExitSuccess }})
		r.ask(promptCopyChoice, 1, "copy\n")
		r.ask(promptFolder, 1, "\""+dest+"\"\n") // Explorer's "Copy as path" form
		five := deleteConfirmPrompt(5)
		r.waitPrompts(five, 1)
		// At the prompt: the preview is on screen and nothing was sent anywhere.
		out := r.log.text()
		r.noRequestAfterTheListing(cp, 0)
		if git.Calls() != 1 {
			t.Fatalf("%d git checks, want 1", git.Calls())
		}
		mustContain(t, out, "Delete 5 repositories, after a local copy of each in:\n  "+dest+"\n", "Repositories (5):")
		for _, w := range warnCopy {
			mustContain(t, out, w)
		}
		for _, n := range []string{"alpha", "beta", "gamma", "delta", "epsilon"} {
			if lineOf(out, "  "+listLogin+"/"+n+" ") == "" {
				t.Errorf("no line for %s:\n%s", n, out)
			}
		}
		for n, want := range map[string]bool{"alpha": true, "epsilon": true, "beta": false, "gamma": false, "delta": false} {
			if got := strings.Contains(lineOf(out, "  "+listLogin+"/"+n+" "), markForks); got != want {
				t.Errorf("%s: forks mark %v, want %v", n, got, want)
			}
		}
		if strings.Count(out, warnForks) != 1 {
			t.Errorf("the forks warning appears %d times", strings.Count(out, warnForks))
		}
		if !strings.Contains(lineOf(out, "  "+listLogin+"/gamma "), "fork") || !strings.Contains(lineOf(out, "  "+listLogin+"/delta "), "archived") ||
			strings.Contains(out, "skipped") {
			t.Errorf("markers or a skipped line wrong:\n%s", out)
		}
		r.in.feed("5\n")
		res := r.wait()
		if res.code != ExitSuccess {
			t.Fatalf("exit %d", res.code)
		}
		if got := listNames(t, root); len(got) != 0 {
			t.Fatalf("the validation left %v", got)
		}
	})
	t.Run("nocopy and no private non-fork", func(t *testing.T) {
		// beta (public) and gamma (private fork): no BR-12.
		snaps := []model.RepoSnapshot{f5Listed()[1], f5Listed()[2]}
		cp := &execfake.Copier{}
		r := startDelete(t, delSetup{fake: true, snaps: snaps, copier: cp, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "NOCOPY\n")
		r.ask(deleteConfirmPrompt(2), 1, "x\n")
		res := r.wait()
		mustContain(t, res.stdout, "Delete 2 repositories, without a local copy.", lineNoCopy)
		for _, w := range warnCopy {
			if strings.Contains(res.stdout, w) {
				t.Fatalf("a BR-08 statement with nocopy: %q", w)
			}
		}
		if strings.Contains(res.stdout, warnForks) || strings.Contains(res.stdout, markForks) {
			t.Fatalf("BR-12 shown for beta and gamma:\n%s", res.stdout)
		}
		assertDeleteCancelled(t, r, res, cp)
	})
}

func TestDeleteConfirmationThroughDispatch(t *testing.T) { // AC-11
	four := f5Listed()[:4]
	prompt := deleteConfirmPrompt(4)
	nbsp := string(rune(0x00a0))
	for _, ok := range []string{"4\n", " 4 \n", "4\r\n", nbsp + "4" + nbsp + "\n"} {
		t.Run(fmt.Sprintf("accepts %q", ok), func(t *testing.T) {
			r := startDelete(t, delSetup{fake: true, snaps: four, batch: func(batchCall) int { return ExitSuccess }})
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(prompt, 1, ok)
			if res := r.wait(); res.code != ExitSuccess || len(r.batchCalls()) != 1 {
				t.Fatalf("exit %d, %d batch calls", res.code, len(r.batchCalls()))
			}
			mustContain(t, r.log.text(), "This action is permanent", "Type 4 to delete 4 repositories")
		})
	}
	arabicFour := string(rune(0x0664))
	for _, bad := range []string{"3\n", "5\n", "yes\n", "y\n", "04\n", "+4\n", "4.0\n", arabicFour + "\n", "\n"} {
		t.Run(fmt.Sprintf("cancels %q", bad), func(t *testing.T) {
			cp := &execfake.Copier{}
			r := startDelete(t, delSetup{fake: true, snaps: four, copier: cp, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(prompt, 1, bad)
			res := r.wait()
			assertDeleteCancelled(t, r, res, cp)
			if strings.Count(res.stdout, prompt) != 1 {
				t.Fatal("a second prompt")
			}
		})
	}
}

func TestDeleteInputRulesThroughDispatch(t *testing.T) { // AC-12
	t.Run("paste at the copy choice: the folder and the number are discarded", func(t *testing.T) {
		root := t.TempDir()
		dest := filepath.Join(root, "backups")
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), batch: func(batchCall) int { return ExitSuccess }})
		r.ask(promptCopyChoice, 1, "copy\n"+dest+"\n2\n")
		r.waitPrompts(promptFolder, 1)
		// The folder prompt waits for the user: the pasted lines did not answer it.
		select {
		case <-r.done:
			t.Fatalf("the command ended on the pasted input; stdout:\n%s", r.log.text())
		case <-time.After(150 * time.Millisecond):
		}
		if !slices.Contains(r.in.dropped(), dest+"\n2\n") {
			t.Fatalf("discarded %q, want the pasted folder and number", r.in.dropped())
		}
		r.in.feed(dest + "\n")
		r.ask(deleteConfirmPrompt(2), 1, "2\n")
		if res := r.wait(); res.code != ExitSuccess {
			t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
		}
	})
	t.Run("stale 4 pending when the confirmation is written is discarded", func(t *testing.T) {
		four := f5Listed()[:4]
		prompt := deleteConfirmPrompt(4)
		var once sync.Once
		r := startDelete(t, delSetup{fake: true, snaps: four, batch: func(batchCall) int { return ExitSuccess },
			prep: func(r *visRun) {
				r.log.afterWrite = func(int) {
					if strings.Contains(r.log.text(), lineNoCopy) {
						once.Do(func() { r.in.feed("4\n") }) // typed after the preview, before the prompt
					}
				}
			}})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.waitPrompts(prompt, 1)
		select {
		case <-r.done:
			t.Fatal("the stale 4 answered the confirmation")
		case <-time.After(150 * time.Millisecond):
		}
		if !slices.Contains(r.in.dropped(), "4\n") {
			t.Fatalf("discarded %q", r.in.dropped())
		}
		r.in.feed("4\n")
		if res := r.wait(); res.code != ExitSuccess || len(r.batchCalls()) != 1 {
			t.Fatalf("exit %d", res.code)
		}
	})
	t.Run("the line given to Confirm is exactly the typed one", func(t *testing.T) {
		cp := &execfake.Copier{}
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.ask(deleteConfirmPrompt(2), 1, "2 \tx\n") // a trailing word is not the number
		assertDeleteCancelled(t, r, r.wait(), cp)
	})
	t.Run("4095 spaces, 4 and x: too long at the confirmation, the reader consumed through the newline", func(t *testing.T) {
		cp := &execfake.Copier{}
		long := strings.Repeat(" ", 4095) + "4x\n"
		r := startDelete(t, delSetup{fake: true, snaps: f5Listed()[:4], copier: cp, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.ask(deleteConfirmPrompt(4), 1, long+"after\n")
		res := r.wait()
		assertDeleteCancelled(t, r, res, cp)
		if _, consumed, _ := r.in.stats(); consumed != len("nocopy\n")+len(long) {
			t.Fatalf("%d bytes consumed, want %d (through the newline, no further)", consumed, len("nocopy\n")+len(long))
		}
	})
	t.Run("the same shape at the copy choice asks again, the selection is kept", func(t *testing.T) {
		long := strings.Repeat(" ", 4095) + "cx\n"
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), batch: func(batchCall) int { return ExitSuccess }})
		r.ask(promptCopyChoice, 1, long)
		r.ask(promptCopyChoice, 2, "nocopy\n")
		r.ask(deleteConfirmPrompt(2), 1, "2\n")
		if res := r.wait(); res.code != ExitSuccess {
			t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
		}
		if got := eligibleItems(r.batchCalls()[0].conf); !slices.Equal(got, []string{"alpha", "beta"}) {
			t.Fatalf("confirmed %v", got)
		}
	})
}

// --- the folder through dispatch (AC-07, AC-08) -------------------------------

func TestDeleteFolderThroughDispatch(t *testing.T) { // AC-07
	root := t.TempDir()
	existing := filepath.Join(root, "existing")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	cases := []struct{ name, typed, shown string }{
		{"existing writable folder", existing, existing},
		{"relative", "rel dir", filepath.Join(root, "rel dir")},
		{"quoted", `"` + filepath.Join(root, "quoted dir") + `"`, filepath.Join(root, "quoted dir")},
		{"missing folder whose parent exists", filepath.Join(root, "missing", "..", "created"), filepath.Join(root, "created")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cp := &execfake.Copier{}
			r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, tc.typed+"\n")
			r.ask(deleteConfirmPrompt(2), 1, "9\n")
			res := r.wait()
			assertDeleteCancelled(t, r, res, cp)
			mustContain(t, res.stdout, "after a local copy of each in:\n  "+tc.shown+"\n")
			if got := listNames(t, root); !slices.Equal(got, []string{"existing"}) {
				t.Fatalf("what remains in the root: %v", got)
			}
			if got := listNames(t, existing); len(got) != 0 {
				t.Fatalf("the check left %v in the folder", got)
			}
		})
	}
}

func TestDeleteUnusableFoldersEndTheCommandBeforeThePreview(t *testing.T) { // AC-07
	root := t.TempDir()
	file := filepath.Join(root, "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"names a file":           file,
		"missing parent":         filepath.Join(root, "no", "such", "dir"),
		"control character":      filepath.Join(root, "a"+hESC+"b"),
		"format character":       filepath.Join(root, "a"+hRLO+"b"),
		"device path":            `\\.\pipe\x`,
		"alternate data stream":  filepath.Join(root, "a") + `:stream`,
		"segment ends in a dot":  filepath.Join(root, "a.", "b"),
		"segment ends in space":  filepath.Join(root, "a ", "b"),
		"COM0":                   filepath.Join(root, "COM0"),
		"lpt1.txt":               filepath.Join(root, "lpt1.txt"),
		"CON with a space":       filepath.Join(root, "CON .txt"),
		"CONIN$":                 filepath.Join(root, "CONIN$"),
		"superscript device":     filepath.Join(root, "COM"+string(rune(0x00b9))),
		"relative with a device": "x" + string(filepath.Separator) + "NUL",
	}
	for name, typed := range bad {
		t.Run(name, func(t *testing.T) {
			before := listNames(t, root)
			cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
			r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, git: git, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, typed+"\n")
			res := r.wait()
			if res.code != ExitFailure {
				t.Fatalf("exit %d, want 1; stderr %q", res.code, res.stderr)
			}
			mustContain(t, res.stderr, "repops delete: the destination folder \"", "cannot be used", "Nothing was copied, deleted or created.")
			if strings.Contains(res.stdout, "Delete 2 repositories") || strings.Contains(res.stdout, deleteConfirmPrompt(2)) {
				t.Fatalf("a preview or a confirmation was shown:\n%s", res.stdout)
			}
			if git.Calls() != 0 || len(cp.Steps) != 0 {
				t.Fatalf("git checked %d times, copier ran %d steps", git.Calls(), len(cp.Steps))
			}
			if !slices.Equal(listNames(t, root), before) {
				t.Fatalf("something was created: %v -> %v", before, listNames(t, root))
			}
			r.noRepositoryRequest()
		})
	}
}

// Deps.GOOS reaches the folder rules (carry-forward 3): the Windows length rule
// applies only when it is "windows". The same folder, the same selection.
func TestDeleteFolderRulesFollowDepsGOOS(t *testing.T) { // AC-08, carry-forward 3
	root := t.TempDir()
	folder := filepath.Join(root, strings.Repeat("d", 70))
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("n", 100)
	snaps := []model.RepoSnapshot{{ID: 1, Owner: listLogin, Name: name, Visibility: "PRIVATE"}}
	if got := len(filepath.Join(folder, name+incompleteSuffix)); got <= ports.WindowsPathLimit {
		t.Fatalf("the fixture is not over the limit: %d bytes", got)
	}
	for goos, wantRefused := range map[string]bool{"windows": true, "linux": false, "darwin": false} {
		t.Run(goos, func(t *testing.T) {
			cp := &execfake.Copier{}
			r := startDelete(t, delSetup{fake: true, snaps: snaps, copier: cp, goos: goos, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, folder+"\n")
			if wantRefused {
				res := r.wait()
				if res.code != ExitFailure {
					t.Fatalf("exit %d, want 1; stderr %q", res.code, res.stderr)
				}
				mustContain(t, res.stderr, "too long", "limit 220 bytes")
				return
			}
			r.ask(deleteConfirmPrompt(1), 1, "7\n")
			assertDeleteCancelled(t, r, r.wait(), cp)
		})
	}
}

// Q-5 (D-065): the one test that touches a real drive root creates one uniquely
// named folder directly under it and checks that nothing is left; the cleanup is
// a directory-only removal.
func TestDeleteMissingFolderDirectlyUnderADriveRoot(t *testing.T) { // AC-07, Q-5
	if runtime.GOOS != "windows" {
		t.Skip("not verified: the drive-root rule is Windows-only")
	}
	suffix := strconv.FormatInt(time.Now().UnixNano(), 16)
	dir := `C:\repops-test-` + suffix
	t.Cleanup(func() {
		if _, err := os.Lstat(dir); err == nil {
			if err := removeDirOnly(dir); err != nil {
				t.Errorf("the folder under the drive root could not be removed: %v", err)
			}
		}
	})
	if _, err := os.Lstat(dir); err == nil {
		t.Fatalf("%s already exists", dir)
	}
	cp := &execfake.Copier{}
	r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, batch: noBatch(t)})
	r.ask(promptCopyChoice, 1, "copy\n")
	r.ask(promptFolder, 1, dir+"\n")
	r.ask(deleteConfirmPrompt(2), 1, "9\n")
	res := r.wait()
	assertDeleteCancelled(t, r, res, cp)
	mustContain(t, res.stdout, "after a local copy of each in:\n  "+dir+"\n")
	if _, err := os.Lstat(dir); err == nil {
		t.Fatalf("%s remains after the run", dir)
	}
}

// --- names that cannot be copied (AC-37) --------------------------------------

func TestDeleteIncompleteSuffixThroughDispatch(t *testing.T) { // AC-37
	alpha := model.RepoSnapshot{ID: 1, Owner: listLogin, Name: "alpha", Visibility: "PRIVATE"}
	a1 := model.RepoSnapshot{ID: 2, Owner: listLogin, Name: "alpha.repops-incomplete", Visibility: "PRIVATE"}
	a2 := model.RepoSnapshot{ID: 3, Owner: listLogin, Name: "ALPHA.Repops-Incomplete", Visibility: "PRIVATE"}
	for name, snaps := range map[string][]model.RepoSnapshot{"suffix first": {a1, alpha}, "suffix last": {alpha, a1},
		"both casings": {a1, a2, alpha}, "only the suffix": {a2}} {
		t.Run("copy refuses: "+name, func(t *testing.T) {
			root := t.TempDir()
			cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
			r := startDelete(t, delSetup{fake: true, snaps: snaps, copier: cp, git: git, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "copy\n")
			res := r.wait()
			if res.code != ExitFailure || strings.Contains(res.stdout, promptFolder) || strings.Contains(res.stdout, "Delete ") {
				t.Fatalf("exit %d, stdout:\n%s", res.code, res.stdout)
			}
			n := 0
			for _, s := range snaps {
				if hasIncompleteSuffix(s.Name) {
					n++
				}
			}
			if lines := strings.Count(res.stderr, "cannot be copied"); lines != n || strings.Count(res.stderr, "\n") != n {
				t.Fatalf("%d refusal lines for %d names:\n%s", lines, n, res.stderr)
			}
			if git.Calls() != 0 || len(cp.Steps) != 0 || len(listNames(t, root)) != 0 {
				t.Fatal("git, the copier or the disk was touched")
			}
			r.noRepositoryRequest()
		})
	}
	t.Run("nocopy lists them and deletes them like any other", func(t *testing.T) {
		rg := &testfakes.Repository{}
		scriptDeletes(rg, false, a1, a2)
		synctest.Test(t, func(t *testing.T) {
			r := startDelete(t, delSetup{fake: true, snaps: []model.RepoSnapshot{a1, a2}, repos: rg})
			r.ask(promptCopyChoice, 1, "nocopy\n")
			r.ask(deleteConfirmPrompt(2), 1, "2\n")
			res := r.wait()
			if res.code != ExitSuccess {
				t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
			}
			mustContain(t, res.stdout, listLogin+"/alpha.repops-incomplete", listLogin+"/ALPHA.Repops-Incomplete", "  succeeded: 2")
			if got := delRequests(rg); len(got) != 4 {
				t.Fatalf("requests %v", got)
			}
		})
	})
}

// --- the call site (AC-17) ----------------------------------------------------

func TestDeleteBatchCallSite(t *testing.T) { // AC-17, S-1
	session := auth.Session{Login: listLogin, Access: ports.NewSecret(sentinelAccess)}
	for _, withCopy := range []bool{true, false} {
		t.Run(fmt.Sprintf("copy=%v", withCopy), func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "backups")
			snaps := f5Listed()[:3]
			store, gw := connectedAs(listLogin, "repo", "delete_repo")
			rg, cp, git := &testfakes.Repository{}, &execfake.Copier{}, &testfakes.GitCheck{}
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey{}, "run"))
			defer cancel()
			r := startDelete(t, delSetup{ctx: ctx, fake: true, snaps: snaps, session: &session, store: store, gw: gw, repos: rg,
				copier: cp, git: git, goos: "freebsd", batch: func(batchCall) int { return 3 }})
			r.ask(promptCopyChoice, 1, map[bool]string{true: "copy\n", false: "nocopy\n"}[withCopy])
			if withCopy {
				r.ask(promptFolder, 1, dest+"\n")
			}
			r.ask(deleteConfirmPrompt(3), 1, "3\nextra line typed after the answer\n")
			res := r.wait()
			atEnd := r.log.snapshot()
			calls := r.batchCalls()
			if len(calls) != 1 || res.code != 3 {
				t.Fatalf("runBatch called %d times; exit %d (the batch's)", len(calls), res.code)
			}
			c := calls[0]
			if c.ctx.Value(ctxKey{}) != "run" {
				t.Error("the batch got another context than the run's")
			}
			if c.cfg.Session.Login != session.Login || c.cfg.Session.Access.Reveal() != sentinelAccess || !c.cfg.EarlierAccess.IsEmpty() {
				t.Errorf("Session %+v, EarlierAccess empty: %v", c.cfg.Session, c.cfg.EarlierAccess.IsEmpty())
			}
			if c.cfg.GOOS != "freebsd" {
				t.Errorf("GOOS = %q, want Deps.GOOS", c.cfg.GOOS)
			}
			if any(c.cfg.Gateway) != any(gw) || any(c.cfg.Store) != any(store) {
				t.Error("Gateway or Store is not the run's")
			}
			op, ok := c.cfg.Operation.(*deletion.Operation)
			if !ok {
				t.Fatalf("Operation is %T, want the real *deletion.Operation", c.cfg.Operation)
			}
			wantOp := plan.Delete()
			if withCopy {
				wantOp = plan.DeleteWithCopy(dest)
			}
			if op.Kind() != c.conf.Operation() || c.conf.Operation() != wantOp {
				t.Errorf("Kind %v, confirmed %v, want %v", op.Kind(), c.conf.Operation(), wantOp)
			}
			if withCopy && any(c.cfg.Copier) != any(cp) {
				t.Errorf("Copier %v, want the injected one", c.cfg.Copier)
			}
			if !withCopy && c.cfg.Copier != nil {
				t.Errorf("a Copier was passed without a copy: %v", c.cfg.Copier)
			}
			if got := eligibleItems(c.conf); !slices.Equal(got, []string{"alpha", "beta", "gamma"}) {
				t.Errorf("confirmed %v", got)
			}
			if len(c.conf.Items()) != 3 {
				t.Errorf("%d confirmed items", len(c.conf.Items()))
			}
			// The operation is built on Deps.Repositories: its first request reaches rg.
			rg.Reads = append(rg.Reads, testfakes.RepoReply{State: ports.RepoState{ID: 1}})
			if _, err := op.Read(context.Background(), session.Access, snaps[0]); err != nil || rg.CallCount(testfakes.MethodGetRepository) != 1 {
				t.Errorf("the operation does not use Deps.Repositories: %v", err)
			}
			// Nothing was discarded or written after the accepted answer; the rest of
			// the typed input is still there for the shell.
			if got := r.log.discards(); got != c.discards {
				t.Errorf("DiscardInput ran %d times after the answer", got-c.discards)
			}
			if last := atEnd[len(atEnd)-1]; !strings.HasSuffix(last, "to delete 3 repositories: ") {
				t.Errorf("something was written after the confirmation prompt: %q", last)
			}
			wantConsumed := len("nocopy\n") + len("3\n")
			if withCopy {
				wantConsumed = len("copy\n") + len(dest+"\n") + len("3\n")
			}
			if _, consumed, _ := r.in.stats(); consumed != wantConsumed {
				t.Errorf("%d bytes consumed, want %d", consumed, wantConsumed)
			}
			if len(cp.Steps) != 0 || git.Calls() != map[bool]int{true: 1, false: 0}[withCopy] {
				t.Errorf("copier steps %d, git checks %d", len(cp.Steps), git.Calls())
			}
		})
	}
}

// --- end to end without a copy (AC-14) ----------------------------------------

func TestDeleteEndToEndWithoutACopy(t *testing.T) { // AC-14, FR-23, FR-27, FR-29, BR-17
	synctest.Test(t, func(t *testing.T) {
		snaps := pairListed()
		rg := &testfakes.Repository{}
		scriptDeletes(rg, false, snaps...)
		cp, git := &execfake.Copier{}, &testfakes.GitCheck{}
		gw := &testfakes.Gateway{}
		store, _ := connectedAs(listLogin, "repo", "delete_repo")
		r := startDelete(t, delSetup{fake: true, snaps: snaps, repos: rg, copier: cp, git: git, store: store, gw: gw})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.ask(deleteConfirmPrompt(2), 1, "2\n")
		res := r.wait()
		if res.code != ExitSuccess {
			t.Fatalf("exit %d; stderr:\n%s\nstdout:\n%s", res.code, res.stderr, res.stdout)
		}
		want := []string{"GET alpha", "DELETE alpha", "GET beta", "DELETE beta"}
		if got := delRequests(rg); !slices.Equal(got, want) {
			t.Fatalf("requests\n got %v\nwant %v", got, want)
		}
		// The second DELETE is at least 1 s after the first, and the wait comes
		// before the second revalidation.
		if gap := rg.Calls[3].At.Sub(rg.Calls[1].At); gap < time.Second {
			t.Errorf("%v between the two deletions", gap)
		}
		if gap := rg.Calls[2].At.Sub(rg.Calls[1].At); gap < time.Second {
			t.Errorf("%v between the first deletion and the second revalidation", gap)
		}
		if res.stderr != "[1/2] "+listLogin+"/alpha\n[2/2] "+listLogin+"/beta\n" {
			t.Errorf("progress lines %q", res.stderr)
		}
		mustContain(t, res.stdout, "Succeeded (2)", "  succeeded: 2", "  failed: 0", "  unknown: 0")
		for _, no := range []string{"local copy:", "Restore and re-publish", "git clone", "incomplete copy folder"} {
			if strings.Contains(res.stdout, no) {
				t.Errorf("a copy line in a report without a copy: %q", no)
			}
		}
		if len(cp.Steps) != 0 || git.Calls() != 0 || len(gw.Calls) != 0 {
			t.Errorf("copier steps %d, git checks %d, gateway calls %d", len(cp.Steps), git.Calls(), len(gw.Calls))
		}
		for _, c := range rg.Calls {
			if c.Method == testfakes.MethodGetRepositoryByID {
				t.Error("a state check without an ambiguous deletion")
			}
		}
	})
}

// --- hostile text and crashes (AC-31, AC-30 (8)) ------------------------------

func TestDeleteHostileTextThroughDispatch(t *testing.T) { // AC-31, NFR-01, NFR-08
	hostile := "evil" + hESC + "]0;PWNED" + hBEL + hRLO + "x" + sentinelAccess + hZWSP + "\r\nFAKE-LINE"
	snaps := []model.RepoSnapshot{{ID: 1, Owner: listLogin, Name: hostile, Visibility: "PRIVATE"},
		{ID: 2, Owner: listLogin, Name: "beta", Visibility: "PUBLIC"}}
	rg := &testfakes.Repository{}
	scriptDeletes(rg, false, snaps...)
	synctest.Test(t, func(t *testing.T) {
		r := startDelete(t, delSetup{fake: true, snaps: snaps, repos: rg})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.ask(deleteConfirmPrompt(2), 1, "2\n")
		res := r.wait() // no sentinel (raw or base64), no raw control, format or separator rune
		if res.code != ExitSuccess {
			t.Fatalf("exit %d; stderr %q", res.code, res.stderr)
		}
		if n := strings.Count(res.stderr, "\n"); n != 2 {
			t.Errorf("%d progress lines, want one per repository:\n%s", n, res.stderr)
		}
		mustContain(t, res.stdout, "evil", string(rune(0x5c))+"x1b", ports.Redacted)
	})
}

// text0x1b is the visible escape of ESC.
func text0x1b() string { return `\x1b` }

// A crash before the confirmation is the short text and exit 1, never the folder.
func TestDeleteCrashTextNeverNamesTheFolder(t *testing.T) { // AC-31, slice 6 carry-forward 1
	root := t.TempDir()
	dest := filepath.Join(root, "secret-folder-name")
	t.Run("panic in the git check", func(t *testing.T) {
		cp := &execfake.Copier{}
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, git: panicGit{}, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "copy\n")
		r.ask(promptFolder, 1, dest+"\n")
		res := r.wait()
		if res.code != ExitFailure || res.stderr != crashMessage+"\n" {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if strings.Contains(res.stdout+res.stderr, "secret-folder-name") && strings.Contains(res.stderr, "secret-folder-name") {
			t.Fatal("the crash text names the folder")
		}
		if got := listNames(t, root); len(got) != 0 {
			t.Fatalf("something was created: %v", got)
		}
	})
	t.Run("panic in runBatch's seam, after the preview", func(t *testing.T) {
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), batch: func(batchCall) int { panic("PANIC-VALUE " + dest) }})
		r.ask(promptCopyChoice, 1, "copy\n")
		r.ask(promptFolder, 1, dest+"\n")
		r.ask(deleteConfirmPrompt(2), 1, "2\n")
		res := r.wait()
		if res.code != ExitFailure || res.stderr != crashMessage+"\n" {
			t.Fatalf("exit %d, stderr %q", res.code, res.stderr)
		}
		if strings.Contains(res.stdout+res.stderr, "PANIC-VALUE") {
			t.Fatal("the panic value was printed")
		}
	})
}

type panicGit struct{}

func (panicGit) CheckGit(context.Context) error { panic("PANIC-VALUE") }

// --- AC-09 through dispatch ---------------------------------------------------

// countingGit counts the calls and passes them to the real check.
type countingGit struct {
	inner ports.GitCheck
	calls atomic.Int32
}

func (c *countingGit) CheckGit(ctx context.Context) error {
	c.calls.Add(1)
	return c.inner.CheckGit(ctx)
}

// A real copier (the test constructor, nothing reachable on the network) counts the
// git processes it starts: "delete completely" starts none and never checks git;
// a copy runs exactly "git --version" before the preview, in isolation folders in
// the temporary location that are gone afterwards.
func TestDeleteGitProcessesThroughDispatch(t *testing.T) { // AC-09
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is missing from PATH: %v", err)
	}
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMPDIR", tmp)
	var starts atomic.Int32
	c, err := gitcopytest.New(gitcopytest.Options{ScopeBase: "https://127.0.0.1:1/", CAFile: "unused-ca.pem",
		OnStart: func(int) { starts.Add(1) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("nocopy starts no git process and never checks git", func(t *testing.T) {
		g := &countingGit{inner: c}
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: c, git: g, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "nocopy\n")
		r.ask(deleteConfirmPrompt(2), 1, "1\n")
		if res := r.wait(); res.code != ExitCancelled {
			t.Fatalf("exit %d", res.code)
		}
		if g.calls.Load() != 0 || starts.Load() != 0 {
			t.Fatalf("%d git checks, %d git processes", g.calls.Load(), starts.Load())
		}
	})
	t.Run("copy runs git --version once, in a temporary folder that is gone", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "backups")
		g := &countingGit{inner: c}
		r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: c, git: g, batch: noBatch(t)})
		r.ask(promptCopyChoice, 1, "copy\n")
		r.ask(promptFolder, 1, dest+"\n")
		r.ask(deleteConfirmPrompt(2), 1, "1\n")
		if res := r.wait(); res.code != ExitCancelled {
			t.Fatalf("exit %d", res.code)
		}
		if g.calls.Load() != 1 || starts.Load() != 1 {
			t.Fatalf("%d git checks, %d git processes, want 1 and 1", g.calls.Load(), starts.Load())
		}
		if left, _ := filepath.Glob(filepath.Join(tmp, "repops-git-*")); len(left) != 0 {
			t.Fatalf("isolation folders left: %v", left)
		}
		if _, err := os.Lstat(dest); err == nil {
			t.Fatal("the destination was created")
		}
	})
	t.Run("git missing or too old: exit 1 before the preview", func(t *testing.T) {
		for name, e := range map[string]error{"missing": ports.ErrGitMissing, "too old": &ports.GitTooOldError{Found: "2.31"}} {
			cp := &execfake.Copier{}
			r := startDelete(t, delSetup{fake: true, snaps: pairListed(), copier: cp, git: &testfakes.GitCheck{Err: e}, batch: noBatch(t)})
			r.ask(promptCopyChoice, 1, "copy\n")
			r.ask(promptFolder, 1, t.TempDir()+"\n")
			res := r.wait()
			if res.code != ExitFailure || strings.Contains(res.stdout, "Delete 2") || !strings.Contains(res.stderr, "2.32") {
				t.Fatalf("%s: exit %d, stdout %q, stderr %q", name, res.code, res.stdout, res.stderr)
			}
		}
	})
}

// --- review (AC-32) -------------------------------------------------------------

// AC-32, the parts a test can see: runBatch is the only caller of exec.Execute;
// the delete operation, the choice constructors and the confirmed set are built
// in one place each; no code outside the command's two files calls them.
func TestDeleteReviewListOfTheCallSite(t *testing.T) { // AC-32
	found := map[string][]string{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				switch fn := x.Fun.(type) {
				case *ast.SelectorExpr:
					if id, ok := fn.X.(*ast.Ident); ok {
						found[id.Name+"."+fn.Sel.Name] = append(found[id.Name+"."+fn.Sel.Name], name)
					}
					if fn.Sel.Name == "Confirm" {
						found["*.Confirm"] = append(found["*.Confirm"], name)
					}
				case *ast.Ident:
					found[fn.Name] = append(found[fn.Name], name)
				}
			case *ast.Ident:
				if x.Name == "runBatch" {
					found["ref runBatch"] = append(found["ref runBatch"], name)
				}
			}
			return true
		})
	}
	want := map[string][]string{
		"exec.Execute":            {"batch.go"},
		"deletion.New":            {"delete.go"},
		"plan.Delete":             {"deleteprompts.go"},
		"plan.DeleteWithCopy":     {"deleteprompts.go"},
		"*.Confirm":               {"dialog.go"},
		"auth.CheckPermission":    {"access.go"},
		"requestDeletePermission": {"select.go"},
	}
	for call, files := range want {
		got := slices.Compact(slices.Clone(found[call]))
		slices.Sort(got)
		if !slices.Equal(got, files) {
			t.Errorf("%s is called in %v, want %v", call, got, files)
		}
	}
	// runBatch is referenced (not called) by the two commands and defined in batch.go.
	refs := slices.Compact(slices.Sorted(slices.Values(found["ref runBatch"])))
	if !slices.Equal(refs, []string{"batch.go", "delete.go", "visibility.go"}) {
		t.Errorf("runBatch is named in %v", refs)
	}
}
