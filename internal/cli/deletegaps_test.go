package cli

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
