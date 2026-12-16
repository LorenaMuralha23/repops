package cli

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// The three small test gaps of the slice 6 validation (QA-S6-7), closed in slice 7.

// A lone double quote is a path of one character, never a pair to strip: stripping
// it would slice out of range (mutant S5 of the validation).
func TestParseFolderALoneQuoteIsNotAPairAndNeverPanics(t *testing.T) { // QA-S6-7
	for _, goos := range []string{"windows", "linux"} {
		for _, in := range []string{`"`, ` " `, "\"\n"} {
			abs, err := parseFolder(in, goos, t.TempDir())
			if err == nil && !strings.Contains(abs, `"`) {
				t.Errorf("%s %q: the quote was dropped: %q", goos, in, abs)
			}
		}
	}
	// Two quotes around nothing are an empty path, refused; around a name they are stripped once.
	if _, err := parseFolder(`""`, "linux", t.TempDir()); err == nil {
		t.Error(`"" was accepted`)
	}
}

// A signal that arrives with the folder answer cancels before anything is
// validated: no check file or check folder is created at all, and none is
// removed (mutant S1 of the validation: the removal hooks would have run).
func TestChooseFolderASignalWithTheAnswerCreatesNoProbe(t *testing.T) { // QA-S6-7
	root := t.TempDir()
	for name, typed := range map[string]string{"existing folder": root, "missing folder": filepath.Join(root, "gh")} {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			ctx := newArmedCtx()
			r.in.onNewline = ctx.arm
			r.in.feed(typed + "\n")
			removals := 0
			env := folderEnv{goos: runtime.GOOS,
				removeFile: func(p string) error { removals++; return removeFileOnly(p) },
				removeDir:  func(p string) error { removals++; return removeDirOnly(p) }}
			if _, code, ok := chooseFolder(ctx, r.p, env, "a", nil, r.stderr); ok || code != ExitCancelled {
				t.Fatalf("got %d, %v", code, ok)
			}
			if removals != 0 {
				t.Fatalf("%d removals: a check was created after the signal", removals)
			}
			if got := listNames(t, root); len(got) != 0 {
				t.Fatalf("%v was created", got)
			}
		})
	}
}

// The layout of the BR-12 block: one empty line, the title, the warning indented,
// and nothing after it (mutant S4 of the validation).
func TestPreviewForksBlockLayout(t *testing.T) { // QA-S6-7
	out := renderDeletePreview(deletePreviewOf(false, f5Items()[0]), nil)
	want := "\n\n" + warnForksTitle + "\n  " + warnForks + "\n"
	if !strings.HasSuffix(out, want) {
		t.Fatalf("the preview does not end with the forks block:\n%q", out)
	}
	if strings.Count(out, warnForksTitle) != 1 {
		t.Fatalf("the title appears %d times", strings.Count(out, warnForksTitle))
	}
}

// QA-S7-3 (slice 7 validation, mutant S1): the refusal texts of the dialogue before
// the preview (a name with the incomplete suffix, an unusable folder) redact the
// run's own tokens, the earlier access token of an upgrade among them. The
// dialogue gets the secrets of the run; a call that passes nil instead (the
// mutant) prints the token in clear and fails here. The token is one the generic
// token pattern of text.Redact does not know, so only the run's secrets can
// redact it.
func TestDeleteDialogueRefusalsRedactTheEarlierToken(t *testing.T) { // QA-S7-3, AC-17, AC-31, NFR-02
	const earlier = "EARLIER-PLAIN-TOKEN-0123456789"
	forms := []string{earlier, base64Of(earlier), base64Of("x-access-token:" + earlier)}
	for _, c := range []struct {
		name   string
		repo   string
		answer string // after "copy"; empty: no folder is asked
		want   string
	}{
		{"incomplete suffix after an upgrade", "x" + earlier + ".repops-incomplete", "", "cannot be copied"},
		{"unusable folder after an upgrade", "alpha", `C:\` + earlier + `\CON` + "\n", "reserved device name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			store, gw := upgradeRig(listLogin, "delete_repo", "repo")
			store.Put(testfakes.StoreAccount, ports.Credential{Login: listLogin, Access: ports.NewSecret(earlier), Refresh: ports.NewSecret(sentinelRefresh)})
			snaps := []model.RepoSnapshot{{ID: 1, Owner: listLogin, Name: c.repo, Visibility: "PRIVATE"}}
			gw.Listings = onePage(repoEntries(snaps)...)
			r := startDelete(t, delSetup{store: store, gw: gw, snaps: snaps, goos: "windows", batch: noBatch(t)})
			r.pick(1)
			r.ask(promptCopyChoice, 1, "copy\n")
			if c.answer != "" {
				r.ask(promptFolder, 1, c.answer)
			}
			res := r.wait()
			if res.code != ExitFailure {
				t.Fatalf("exit %d; stdout:\n%s\nstderr:\n%s", res.code, res.stdout, res.stderr)
			}
			mustContain(t, res.stderr, c.want, text.Redacted)
			for _, f := range forms {
				if strings.Contains(res.stdout+res.stderr, f) {
					t.Fatalf("the earlier token appears in the output (%.12s...):\n%s\n%s", f, res.stdout, res.stderr)
				}
			}
			r.noRepositoryRequest()
		})
	}
}
