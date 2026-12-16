package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// Tests of the prompts of "repops delete" before the preview (UC-05 plan §3.4 to
// §3.7): AC-06, AC-07, AC-08, AC-12 (paste at the copy choice), AC-13 (in
// process, the prompts, the validation and the git check), AC-31 (folder text)
// and AC-37 (refusal). Hostile text is built from code points.

const deleteCancelLine = "repops delete: " + msgDeleteCancelled

// listNames returns the names of the entries of dir.
func listNames(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// makeDirLink creates a directory link: a junction on Windows (no privilege
// needed), a symbolic link elsewhere. The test is skipped, never passed, when
// the link cannot be made.
func makeDirLink(t *testing.T, link, target string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink /J: %v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
}

// --- the copy choice (AC-06) -------------------------------------------------

func TestParseCopyChoice(t *testing.T) {
	cases := []struct {
		in    string
		want  copyChoice
		empty bool
	}{
		{"copy\n", choiceCopy, false}, {"COPY\n", choiceCopy, false}, {" Copy \r\n", choiceCopy, false},
		{"nocopy\n", choiceNoCopy, false}, {"NoCopy", choiceNoCopy, false}, {"\t NOCOPY\t\r\n", choiceNoCopy, false},
		{hNBSP + "copy" + hNBSP + "\n", choiceCopy, false},
		{"", choiceNone, true}, {"\n", choiceNone, true}, {"  \r\n", choiceNone, true},
		{"yes\n", choiceNone, false}, {"1\n", choiceNone, false}, {"no copy\n", choiceNone, false},
		{"co py\n", choiceNone, false}, {"copy nocopy\n", choiceNone, false}, {"c\n", choiceNone, false},
		{"copy" + hZWSP + "\n", choiceNone, false}, {"\"copy\"\n", choiceNone, false},
		// Unicode folding must not turn look-alikes into the words.
		{"nocopy" + hDot + "\n", choiceNone, false}, {"COPY" + hDot + "\n", choiceNone, false},
		{"delete\n", choiceNone, false}, {"delete completely\n", choiceNone, false},
	}
	for _, c := range cases {
		got, empty := parseCopyChoice(c.in)
		if got != c.want || empty != c.empty {
			t.Errorf("parseCopyChoice(%q) = %v, %v; want %v, %v", c.in, got, empty, c.want, c.empty)
		}
	}
}

func TestAskCopyChoiceAcceptsTheTwoWords(t *testing.T) {
	for in, want := range map[string]copyChoice{"copy\n": choiceCopy, "  NoCopy  \r\n": choiceNoCopy} {
		r := typedRig(t, in)
		got, code, ok := askCopyChoice(context.Background(), r.p, r.stderr)
		if !ok || got != want || code != ExitSuccess {
			t.Fatalf("%q: got %v, %d, %v", in, got, code, ok)
		}
		if r.stderr.Len() != 0 || strings.Contains(r.log.text(), msgCopyChoiceInvalid) {
			t.Fatalf("a message was printed: stderr %q stdout %q", r.stderr, r.log.text())
		}
	}
}

func TestAskCopyChoiceAsksAgainAndKeepsGoing(t *testing.T) { // AC-06: typo, yes, 1, 4,097 bytes
	bad := []string{"cpy", "yes", "1", "no copy", "delete", "COPY" + hDot, strings.Repeat(" ", 4095) + "copy" + "x"}
	for _, b := range bad {
		t.Run(fmt.Sprintf("%.20q", b), func(t *testing.T) {
			r := typedRig(t, b+"\nnocopy\n")
			got, code, ok := askCopyChoice(context.Background(), r.p, r.stderr)
			if !ok || got != choiceNoCopy || code != ExitSuccess {
				t.Fatalf("got %v, %d, %v", got, code, ok)
			}
			out := r.log.text()
			if strings.Count(out, msgCopyChoiceInvalid+"\n") != 1 || strings.Count(out, promptCopyChoice) != 2 {
				t.Fatalf("stdout must hold one message and two prompts:\n%q", out)
			}
			if r.stderr.Len() != 0 {
				t.Fatalf("stderr %q: the re-ask message is part of the dialogue", r.stderr)
			}
			want := []string{"D", "W:" + promptCopyChoice, "W:" + msgCopyChoiceInvalid + "\n", "D", "W:" + promptCopyChoice}
			if got := r.log.snapshot(); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Fatalf("order %q, want %q", got, want)
			}
		})
	}
}

func TestAskCopyChoiceExactlyTheCapIsNotTooLong(t *testing.T) {
	// 4,096 bytes with the line ending: the cap rule does not cut it; the word decides.
	r := typedRig(t, strings.Repeat(" ", 4090)+"copy\n")
	if got, _, ok := askCopyChoice(context.Background(), r.p, r.stderr); !ok || got != choiceCopy {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestAskCopyChoiceAsksAgainWithoutLimit(t *testing.T) { // UC-04 A-3
	r := typedRig(t, strings.Repeat("cpy\n", 200)+"copy\n")
	if got, _, ok := askCopyChoice(context.Background(), r.p, r.stderr); !ok || got != choiceCopy {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestAskCopyChoiceCancels(t *testing.T) { // AC-06, AC-13: no default
	for name, in := range map[string]string{"empty line": "\n", "empty CRLF": "\r\n", "white space": "   \n",
		"end of input": "", "partial line then end of input": "copy"} {
		t.Run(name, func(t *testing.T) {
			r := typedRig(t, in)
			got, code, ok := askCopyChoice(context.Background(), r.p, r.stderr)
			if ok || got != choiceNone || code != ExitCancelled {
				t.Fatalf("got %v, %d, %v; want a cancel with exit 4", got, code, ok)
			}
			if r.stderr.String() != deleteCancelLine+"\n" {
				t.Fatalf("stderr %q", r.stderr)
			}
			if strings.Contains(r.log.text(), msgCopyChoiceInvalid) {
				t.Fatal("a cancel must not show the re-ask message")
			}
			if r.log.discards() != 2 {
				t.Fatalf("%d discards, want one before the prompt and one at the ending", r.log.discards())
			}
		})
	}
}

func TestAskCopyChoiceSignals(t *testing.T) { // AC-13
	t.Run("while waiting", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int, 1)
		go func() {
			_, code, _ := askCopyChoice(ctx, r.p, r.stderr)
			done <- code
		}()
		r.in.waitBlocked(t)
		cancel()
		if code := <-done; code != ExitCancelled {
			t.Fatalf("exit %d, want 4", code)
		}
		if r.stderr.String() != deleteCancelLine+"\n" {
			t.Fatalf("stderr %q", r.stderr)
		}
	})
	t.Run("before the prompt", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, code, ok := askCopyChoice(ctx, r.p, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
		if strings.Contains(r.log.text(), promptCopyChoice) {
			t.Fatal("the prompt was written with a done context")
		}
	})
	t.Run("with a valid answer", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx := newArmedCtx()
		r.in.onNewline = ctx.arm
		r.in.feed("copy\n")
		if got, code, ok := askCopyChoice(ctx, r.p, r.stderr); ok || code != ExitCancelled || got != choiceNone {
			t.Fatalf("got %v, %d, %v; a signal that arrived with the answer cancels", got, code, ok)
		}
	})
}

func TestAskCopyChoiceTerminalFailures(t *testing.T) {
	want := "repops delete: " + msgDeleteTerminalFail + "\nrepops delete: " + msgSelectTerminalTodo + "\n"
	t.Run("read", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.readErr = errors.New("SENTINEL-READ-ERROR")
		if _, code, ok := askCopyChoice(context.Background(), r.p, r.stderr); ok || code != ExitFailure {
			t.Fatalf("got %d, %v", code, ok)
		}
		if r.stderr.String() != want {
			t.Fatalf("stderr %q", r.stderr)
		}
	})
	t.Run("prompt write", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.p.out = failWriter{}
		if _, code, ok := askCopyChoice(context.Background(), r.p, r.stderr); ok || code != ExitFailure {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
	t.Run("re-ask message write", func(t *testing.T) {
		r := typedRig(t, "cpy\ncopy\n")
		n := 0
		r.p.out = writerFunc(func(p []byte) (int, error) {
			n++
			if n == 2 { // the prompt is the first write, the message the second
				return 0, errors.New("write failed")
			}
			return r.log.Write(p)
		})
		if _, code, ok := askCopyChoice(context.Background(), r.p, r.stderr); ok || code != ExitFailure {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
	t.Run("panic in the reader", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.panicVal = "SENTINEL-PANIC"
		_, code, ok := askCopyChoice(context.Background(), r.p, r.stderr)
		all := r.stderr.String() + r.log.text()
		if ok || code != ExitFailure || strings.Contains(all, "SENTINEL") || strings.Contains(all, "goroutine") {
			t.Fatalf("got %d, %v:\n%s", code, ok, all)
		}
	})
}

// --- folder parsing (AC-07, AC-31) -------------------------------------------

func TestParseFolderRemovesWhiteSpaceAndOnePairOfQuotes(t *testing.T) { // S-4
	dir := t.TempDir()
	cases := []struct{ in, want string }{
		{dir + "\n", dir},
		{"  " + dir + "  \r\n", dir},
		{"\"" + dir + "\"\n", dir},
		{"  \"" + dir + "\"  \n", dir},
		{hNBSP + dir + hNBSP + "\n", dir},
		// Cleaned: a trailing separator and "." segments go.
		{dir + string(filepath.Separator) + "." + string(filepath.Separator) + "\n", dir},
		{filepath.Join(dir, "a", "..") + "\n", dir},
	}
	for _, c := range cases {
		got, err := parseFolder(c.in, runtime.GOOS, "")
		if err != nil || got != c.want {
			t.Errorf("parseFolder(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	// Only ONE pair: a second pair is part of the name and, as text, kept.
	if got, err := parseFolder("\"\""+filepath.Join(dir, "x")+"\"\"", "linux", dir); err != nil || !strings.Contains(got, "\"") {
		t.Errorf("a second pair of quotes must stay: %q, %v", got, err)
	}
	// A single quote, a quote on one side only, and other quotes are not removed.
	for _, in := range []string{"\"" + dir, dir + "\"", "'" + dir + "'"} {
		got, err := parseFolder(in, "linux", dir)
		if err == nil && (got == dir || got == filepath.Clean(dir)) {
			t.Errorf("parseFolder(%q) interpreted the quotes: %q", in, got)
		}
	}
}

func TestParseFolderResolvesARelativePathAgainstTheCurrentFolder(t *testing.T) {
	cwd := t.TempDir()
	got, err := parseFolder("backups\\..\\gh/x\n", "linux", cwd)
	want := filepath.Join(cwd, "backups\\..\\gh", "x") // a backslash is not a separator off Windows
	if runtime.GOOS == "windows" {
		want = filepath.Join(cwd, "gh", "x")
	}
	if err != nil || got != want || !filepath.IsAbs(got) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	// Without a current folder a relative path cannot be resolved.
	if _, err := parseFolder("rel", "linux", ""); err == nil || !strings.Contains(err.Error(), "current folder") {
		t.Fatalf("got %v", err)
	}
}

// QA's "an empty path would resolve to the current folder": never.
func TestParseFolderRefusesAnEmptyPath(t *testing.T) {
	for _, in := range []string{"\"\"\n", "\"\""} {
		if got, err := parseFolder(in, "linux", t.TempDir()); err == nil {
			t.Errorf("parseFolder(%q) = %q, nil: an empty path must not become the current folder", in, got)
		}
	}
}

func TestParseFolderRefusesControlAndFormatCharacters(t *testing.T) { // AC-07, AC-31
	dir := t.TempDir()
	for name, r := range map[string]rune{"ESC": 0x1b, "LF inside": '\n', "CR inside": '\r', "TAB": '\t', "NUL": 0,
		"DEL": 0x7f, "C1 NEL": 0x85, "RLO": 0x202e, "ZWSP": 0x200b, "LS": 0x2028, "PS": 0x2029, "BOM": 0xfeff} {
		t.Run(name, func(t *testing.T) {
			in := dir + string(filepath.Separator) + "a" + string(r) + "b"
			if _, err := parseFolder(in, "linux", dir); err == nil || err.Error() != folderDetailText {
				t.Fatalf("parseFolder(%q): %v, want %q", in, err, folderDetailText)
			}
		})
	}
	// Invalid UTF-8 would be shown differently from the path used.
	in := dir + string(filepath.Separator) + "a" + string([]byte{0xff}) + "b"
	if _, err := parseFolder(in, "linux", dir); err == nil || err.Error() != folderDetailText {
		t.Fatalf("invalid UTF-8: %v", err)
	}
}

// The Windows rules are textual and run on every OS through the injected GOOS
// (AC-07, AC-08, plan §3.5 rule 3).
func TestWindowsPathProblemTable(t *testing.T) {
	sup1, sup2, sup3 := string(rune(0xb9)), string(rune(0xb2)), string(rune(0xb3))
	refused := map[string]string{
		`\\.\C:\x`: folderDetailDevice, `\\?\C:\x`: folderDetailDevice, `//./C:/x`: folderDetailDevice,
		`//?/C:/x`: folderDetailDevice, `\/?\C:\x`: folderDetailDevice, `\\.`: folderDetailDevice, `\\?`: folderDetailDevice,
		`C:\a:b`: folderDetailColon, `C:\a.txt:stream`: folderDetailColon, `:x`: folderDetailColon,
		`1:\x`: folderDetailColon, `\:x`: folderDetailColon, `C::\x`: folderDetailColon, `C:\x:`: folderDetailColon,
		`C:\dir.\x`: folderDetailTrailing, `C:\dir \x`: folderDetailTrailing, `C:\x\...`: folderDetailTrailing,
		`C:\x\last.`: folderDetailTrailing, `C:\x\last `: folderDetailTrailing, `C:/x/ `: folderDetailTrailing,
		`C:\COM0`: folderDetailReserved, `C:\COM9`: folderDetailReserved, `C:\lpt1.txt`: folderDetailReserved,
		`C:\LPT0`: folderDetailReserved, `C:\CON .txt`: folderDetailReserved, `C:\CONIN$`: folderDetailReserved,
		`C:\conout$`: folderDetailReserved, `C:\Aux`: folderDetailReserved, `C:\nul`: folderDetailReserved,
		`C:\prn.tar.gz`: folderDetailReserved, `C:\con`: folderDetailReserved, `C:\a\NUL.x\b`: folderDetailReserved,
		`C:\com` + sup1: folderDetailReserved, `C:\COM` + sup2 + `.txt`: folderDetailReserved,
		`C:\lpt` + sup3: folderDetailReserved, `C:\LPT` + sup1 + ` .x`: folderDetailReserved,
		`C:\CON  .a.b`: folderDetailReserved, `\\server\share\com1`: folderDetailReserved,
	}
	for in, want := range refused {
		if got := windowsPathProblem(in); got != want {
			t.Errorf("windowsPathProblem(%q) = %q, want %q", in, got, want)
		}
	}
	accepted := []string{`C:\data`, `C:\`, `C:`, `C:\x\..\y`, `C:\a.b`, `C:\.hidden`, `C:\data\.`, `C:\..`, `C:\x\.\y`,
		`C:\con1`, `C:\COM10`, `C:\comx`, `C:\lpt`, `C:\com`, `C:\console`, `C:\conin`, `C:\auxiliary`, `C:\nul0`,
		`\\server\share\x`, `\\server\share`, `D:/a/b`, `relative\path`, `a b\c d`, `C:\COM` + sup1 + `x`,
		"C:\\caf" + string(rune(0xe9)), `C:\com5x`}
	for _, in := range accepted {
		if got := windowsPathProblem(in); got != "" {
			t.Errorf("windowsPathProblem(%q) = %q, want it accepted", in, got)
		}
	}
}

// The same rules through parseFolder: a Windows destination is refused before
// anything is created (QA-S4-7), and the rules do not apply to another GOOS.
func TestParseFolderAppliesTheWindowsRulesOnlyForWindows(t *testing.T) {
	cwd := t.TempDir()
	for _, in := range []string{`C:\CON`, `C:\x\COM0`, `C:\x\lpt1.txt`, `C:\CON .txt`, `C:\CONIN$`, `C:\x\dir.`, "\"C:\\x\\dir \"",
		`\\?\C:\x`, `\\.\C:\x`, `C:\x:stream`, "C:\\x\\com" + string(rune(0xb9))} {
		if _, err := parseFolder(in+"\n", "windows", cwd); err == nil {
			t.Errorf("parseFolder(%q, windows) was accepted", in)
		}
	}
	for _, in := range []string{"CON", "x/COM0", "lpt1.txt", "dir.", "a:b"} {
		if got, err := parseFolder(in+"\n", "linux", cwd); err != nil || !filepath.IsAbs(got) {
			t.Errorf("parseFolder(%q, linux) = %q, %v: the Windows rules must not apply", in, got, err)
		}
		if got, err := parseFolder(in+"\n", "darwin", cwd); err != nil || !filepath.IsAbs(got) {
			t.Errorf("parseFolder(%q, darwin) = %q, %v: the Windows rules must not apply", in, got, err)
		}
	}
}

// QA slice 4 opinion 5: the rule of reserved names is written in the command and
// in the copier (they cannot import each other). This table is the same, row for
// row, as TestReservedNameTableOfTheCommand in the copier's tests; a drift fails
// one of the two. The superscript names are the command's only (SQ-6).
var reservedNameTable = []struct {
	name     string
	reserved bool
}{
	{"CON", true}, {"con", true}, {"Con", true}, {"PRN", true}, {"AUX", true}, {"NUL", true}, {"nul.txt", true},
	{"COM0", true}, {"com1", true}, {"COM9", true}, {"LPT0", true}, {"lpt1", true}, {"LPT9.txt", true},
	{"CONIN$", true}, {"conout$", true}, {"CON .txt", true}, {"aux  .a.b", true}, {"com1.tar.gz", true},
	{"COM10", false}, {"CON1", false}, {"COMX", false}, {"LPT", false}, {"COM", false}, {"console", false},
	{"conin", false}, {"nul0", false}, {"xcon", false}, {"con-x", false}, {".con", false}, {"", false},
	{"a.con", false}, {"K", false},
	// Kelvin sign and long s fold to ASCII under Unicode folding, never under Go's rule.
	{string(rune(0x212a)), false}, {"AU" + string(rune(0x17f)), false}, {"nu" + string(rune(0x17f)) + "l", false},
}

func TestReservedNameTable(t *testing.T) {
	for _, c := range reservedNameTable {
		if got := isReservedWindowsName(c.name); got != c.reserved {
			t.Errorf("isReservedWindowsName(%q) = %v, want %v", c.name, got, c.reserved)
		}
	}
	for _, c := range []string{"COM", "LPT"} {
		for _, s := range superscriptDigits {
			if !isReservedWindowsName(c + s) {
				t.Errorf("%s + %q must be reserved (SQ-6)", c, s)
			}
		}
	}
}

// --- the Windows length rule (AC-08) -----------------------------------------

// winJoin is filepath.Join of Windows for the roots the tests use, so the rule
// is testable on every OS (AC-08): a separator is added unless the left side
// already ends with one (a drive root and a UNC share root).
func winJoin(elem ...string) string {
	out := elem[0]
	for _, e := range elem[1:] {
		if strings.HasSuffix(out, `\`) {
			out += e
		} else {
			out += `\` + e
		}
	}
	return out
}

// On Windows itself, winJoin is the real function for these inputs, so the
// stand-in cannot drift from what the copier runs.
func TestWinJoinIsFilepathJoinOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("filepath.Join is the Windows function only on Windows")
	}
	for _, abs := range []string{`C:\`, `C:\dir`, `C:\dir\sub`, `\\srv\share\`, `\\srv\share\dir`} {
		if a, b := winJoin(abs, "n.repops-incomplete"), filepath.Join(abs, "n.repops-incomplete"); a != b {
			t.Errorf("winJoin(%q) = %q, filepath.Join = %q", abs, a, b)
		}
	}
}

// nameForLength returns an ASCII name that makes the temporary path exactly
// total bytes long under abs.
func nameForLength(abs string, total int) string {
	base := len(winJoin(abs, incompleteSuffix))
	return strings.Repeat("a", total-base)
}

func TestPathLengthBoundary(t *testing.T) { // AC-08, QA-P5-11
	envWin := folderEnv{goos: "windows", join: winJoin}
	for _, abs := range []string{`C:\data`, `C:\`, `\\srv\share\`, `\\srv\share\dir`, `C:\a\b\c`} {
		t.Run(abs, func(t *testing.T) {
			ok := nameForLength(abs, 220)
			if got := len(winJoin(abs, ok+incompleteSuffix)); got != 220 {
				t.Fatalf("test setup: %d bytes", got)
			}
			if err := checkPathLength(abs, ok, envWin); err != nil {
				t.Fatalf("220 bytes refused: %v", err)
			}
			err := checkPathLength(abs, ok+"a", envWin)
			var fe *folderError
			if !errors.As(err, &fe) || !strings.Contains(fe.detail, "limit 220 bytes") || !strings.Contains(fe.detail, "on Windows") {
				t.Fatalf("221 bytes: %v", err)
			}
			if got := checkPathLength(abs, ok+"a", folderEnv{goos: "linux", join: winJoin}); got != nil {
				t.Fatalf("no check applies off Windows: %v", got)
			}
			if got := checkPathLength(abs, ok+"a", folderEnv{goos: "darwin"}); got != nil {
				t.Fatalf("no check applies off Windows: %v", got)
			}
		})
	}
}

func TestPathLengthCountsUTF8BytesNotCharacters(t *testing.T) { // AC-08, D-035
	envWin := folderEnv{goos: "windows", join: winJoin}
	abs := `C:\data`
	e := string(rune(0xe9)) // two bytes
	// 100 characters of two bytes: fewer than 220 characters, more than 220 bytes with the rest.
	long := strings.Repeat(e, 100)
	if n := len([]rune(winJoin(abs, long+incompleteSuffix))); n > 220 {
		t.Fatalf("setup: %d characters", n)
	}
	if len(winJoin(abs, long+incompleteSuffix)) <= 220 {
		t.Fatal("setup: the path must be over 220 bytes")
	}
	if checkPathLength(abs, long, envWin) == nil {
		t.Fatal("a path within 220 characters but over 220 bytes must be refused")
	}
	// Exactly 220 bytes with multi-byte characters is accepted; one more byte is refused.
	pad := 220 - len(winJoin(abs, incompleteSuffix))
	name := strings.Repeat(e, pad/2) + strings.Repeat("a", pad%2)
	if got := len(winJoin(abs, name+incompleteSuffix)); got != 220 {
		t.Fatalf("setup: %d bytes", got)
	}
	if err := checkPathLength(abs, name, envWin); err != nil {
		t.Fatalf("220 bytes with multi-byte characters refused: %v", err)
	}
	if checkPathLength(abs, name+"a", envWin) == nil {
		t.Fatal("221 bytes accepted")
	}
	// A non-ASCII folder is counted in bytes too.
	absU := `C:\` + strings.Repeat(e, 20)
	nameU := strings.Repeat("a", 220-len(winJoin(absU, incompleteSuffix)))
	if checkPathLength(absU, nameU, envWin) != nil || checkPathLength(absU, nameU+"a", envWin) == nil {
		t.Fatal("the boundary is not exact with a non-ASCII folder")
	}
}

func TestLongestNameIsTheOneWithMostBytes(t *testing.T) { // AC-08: not the first
	items := []model.RepoSnapshot{{Name: "short"}, {Name: "a-much-longer-name"}, {Name: strings.Repeat(string(rune(0xe9)), 12)},
		{Name: "tiny"}}
	if got := longestName(items); got != strings.Repeat(string(rune(0xe9)), 12) {
		t.Fatalf("longest = %q: bytes, not characters", got)
	}
	if got := longestName(items[:2]); got != "a-much-longer-name" {
		t.Fatalf("longest = %q", got)
	}
	if longestName(nil) != "" {
		t.Fatal("no names: empty")
	}
}

func TestPathLimitIsTheSharedConstant(t *testing.T) { // QA slice 4 Q13
	abs := `C:\data`
	env := folderEnv{goos: "windows", join: winJoin}
	at := nameForLength(abs, ports.WindowsPathLimit)
	if checkPathLength(abs, at, env) != nil || checkPathLength(abs, at+"a", env) == nil {
		t.Fatal("the rule is not ports.WindowsPathLimit")
	}
	if ports.WindowsPathLimit != 220 {
		t.Fatalf("ports.WindowsPathLimit = %d", ports.WindowsPathLimit)
	}
}

// --- folder validation (AC-07) -----------------------------------------------

func TestValidateFolderAcceptsAnExistingWritableFolderAndLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := validateFolder(dir, "alpha", folderEnv{goos: runtime.GOOS}); err != nil {
		t.Fatal(err)
	}
	if got := listNames(t, dir); len(got) != 0 {
		t.Fatalf("the check left %q", got)
	}
}

func TestValidateFolderProbeIsExclusiveAndNamedAsRecognizable(t *testing.T) {
	dir := t.TempDir()
	var seen string
	env := folderEnv{goos: runtime.GOOS, removeFile: func(p string) error {
		seen = p
		return removeFileOnly(p)
	}}
	if err := validateFolder(dir, "a", env); err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(seen)
	if filepath.Dir(seen) != dir || !strings.HasPrefix(base, probePrefix) || len(base) != len(probePrefix)+16 {
		t.Fatalf("probe %q: want %q plus 16 hex characters inside the folder", seen, probePrefix)
	}
}

func TestValidateFolderMissingFolderWithAnExistingParent(t *testing.T) { // OQ-2: probe folder, gone
	parent := t.TempDir()
	missing := filepath.Join(parent, "gh")
	if err := validateFolder(missing, "alpha", folderEnv{goos: runtime.GOOS}); err != nil {
		t.Fatal(err)
	}
	if got := listNames(t, parent); len(got) != 0 {
		t.Fatalf("the folder created by the check still exists: %q", got)
	}
}

func TestValidateFolderRefusals(t *testing.T) { // AC-07
	root := t.TempDir()
	file := filepath.Join(root, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := folderEnv{goos: runtime.GOOS}
	cases := []struct{ name, path, detail string }{
		{"a file", file, folderDetailNotFolder},
		{"missing parent", filepath.Join(root, "no", "such", "dir"), folderDetailNoParent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateFolder(c.path, "alpha", env)
			var fe *folderError
			if !errors.As(err, &fe) || fe.detail != c.detail || fe.shown != c.path {
				t.Fatalf("got %v, want detail %q", err, c.detail)
			}
		})
	}
	if got := listNames(t, root); strings.Join(got, "|") != "afile" {
		t.Fatalf("a refusal created something: %q", got)
	}
	if !strings.Contains(folderDetailNoParent, "create the parent folder first") {
		t.Fatal("QA-S5-13 message")
	}
}

func TestValidateFolderALinkToAFolderIsAllowed(t *testing.T) { // SQ-5
	root := t.TempDir()
	target := filepath.Join(root, "real")
	if err := os.Mkdir(target, 0o777); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	makeDirLink(t, link, target)
	if err := validateFolder(link, "alpha", folderEnv{goos: runtime.GOOS}); err != nil {
		t.Fatalf("a link to a folder as the destination: %v", err)
	}
	if got := listNames(t, target); len(got) != 0 {
		t.Fatalf("the check left %q", got)
	}
}

func TestValidateFolderAnUnwritableFolderIsRefused(t *testing.T) { // AC-07
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		// Deny "create file" and "create folder" to Everyone, then lift it before
		// the temporary folder is removed.
		if out, err := exec.Command("icacls", dir, "/deny", "*S-1-1-0:(OI)(CI)(WD,AD)").CombinedOutput(); err != nil {
			t.Skipf("icacls: %v: %s", err, out)
		}
		t.Cleanup(func() {
			_ = exec.Command("icacls", dir, "/remove:d", "*S-1-1-0").Run()
		})
	} else {
		if os.Geteuid() == 0 {
			t.Skip("root can write to a read-only folder")
		}
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	}
	err := validateFolder(dir, "alpha", folderEnv{goos: runtime.GOOS})
	var fe *folderError
	if !errors.As(err, &fe) || fe.detail != folderDetailNotWrite {
		t.Fatalf("got %v, want %q", err, folderDetailNotWrite)
	}
}

// SQ-7: a check file that cannot be removed makes the folder unusable, and the
// message names the leftover.
func TestValidateFolderNamesALeftoverCheckFile(t *testing.T) {
	dir := t.TempDir()
	env := folderEnv{goos: runtime.GOOS, removeFile: func(string) error { return errors.New("denied") }}
	err := validateFolder(dir, "alpha", env)
	var fe *folderError
	if !errors.As(err, &fe) {
		t.Fatalf("got %v", err)
	}
	left := listNames(t, dir)
	if len(left) != 1 || !strings.HasPrefix(left[0], probePrefix) {
		t.Fatalf("leftover %q", left)
	}
	if want := fmt.Sprintf(folderDetailProbeLeft, filepath.Join(dir, left[0])); fe.detail != want {
		t.Fatalf("detail %q, want %q", fe.detail, want)
	}
}

// QA-P5-1 item 3: the check folder is removed with a directory-only call, so a
// file that appeared in it is never deleted.
func TestValidateFolderMissingFolderIsRemovedDirectoryOnly(t *testing.T) {
	parent := t.TempDir()
	missing := filepath.Join(parent, "gh")
	env := folderEnv{goos: runtime.GOOS, removeDir: func(p string) error {
		if err := os.WriteFile(filepath.Join(p, "appeared"), []byte("x"), 0o600); err != nil {
			t.Error(err)
		}
		return removeDirOnly(p)
	}}
	err := validateFolder(missing, "alpha", env)
	var fe *folderError
	if !errors.As(err, &fe) || fe.detail != fmt.Sprintf(folderDetailProbeLeft, missing) {
		t.Fatalf("got %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(missing, "appeared")); err != nil || string(b) != "x" {
		t.Fatalf("the file that appeared was removed or changed: %v", err)
	}
}

func TestRemoveFileOnlyNeverRemovesAFolder(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := removeFileOnly(sub); err == nil {
		t.Fatal("removeFileOnly removed a folder")
	}
	f := filepath.Join(dir, "f")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeDirOnly(f); err == nil {
		t.Fatal("removeDirOnly removed a file")
	}
	if err := os.WriteFile(filepath.Join(sub, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeDirOnly(sub); err == nil {
		t.Fatal("removeDirOnly removed a non-empty folder")
	}
	if err := removeFileOnly(f); err != nil {
		t.Fatal(err)
	}
}

// The checks run in the order of the plan: the length rule comes after the
// existence rules and before the write check, so nothing is created for a path
// that is refused for its length.
func TestValidateFolderLengthIsCheckedBeforeAnythingIsCreated(t *testing.T) {
	parent := t.TempDir()
	missing := filepath.Join(parent, "gh")
	env := folderEnv{goos: "windows", join: winJoin}
	long := strings.Repeat("a", 300)
	err := validateFolder(missing, long, env)
	var fe *folderError
	if !errors.As(err, &fe) || !strings.Contains(fe.detail, "limit 220 bytes") {
		t.Fatalf("got %v", err)
	}
	if got := listNames(t, parent); len(got) != 0 {
		t.Fatalf("a refused path left %q", got)
	}
	// An existing folder is refused for its length without a check file.
	dir := t.TempDir()
	if err := validateFolder(dir, long, env); err == nil {
		t.Fatal("accepted")
	}
	if got := listNames(t, dir); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

// --- the folder prompt, parsing and validation together ----------------------

func TestChooseFolderAcceptsAndShowsTheAbsolutePath(t *testing.T) { // AC-07
	root := t.TempDir()
	missing := filepath.Join(root, "gh")
	existing := filepath.Join(root, "ex")
	if err := os.Mkdir(existing, 0o777); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, in, want string }{
		{"existing", existing + "\n", existing},
		{"quoted", "\"" + existing + "\"\r\n", existing},
		{"relative", "ex\n", existing},
		{"relative with ..", filepath.Join("ex", "..", "ex") + "\n", existing},
		{"missing with an existing parent", missing + "\n", missing},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := typedRig(t, c.in)
			got, code, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS, cwd: root}, "alpha", nil, r.stderr)
			if !ok || code != ExitSuccess || got != c.want || !filepath.IsAbs(got) {
				t.Fatalf("got %q, %d, %v; want %q", got, code, ok, c.want)
			}
			if r.stderr.Len() != 0 {
				t.Fatalf("stderr %q", r.stderr)
			}
			if got := listNames(t, root); strings.Join(got, "|") != "ex" {
				t.Fatalf("nothing may remain: %q", got)
			}
			if got := listNames(t, existing); len(got) != 0 {
				t.Fatalf("the check left %q", got)
			}
		})
	}
}

func TestChooseFolderUnusableIsExit1WithTheCheckNamed(t *testing.T) { // AC-07
	root := t.TempDir()
	file := filepath.Join(root, "afile")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, in, detail string }{
		{"a file", file, folderDetailNotFolder},
		{"missing parent", filepath.Join(root, "x", "y"), folderDetailNoParent},
		{"control character", filepath.Join(root, "a"+string(rune(0x1b))+"[2J"), folderDetailText},
		{"RLO", filepath.Join(root, "a"+hRLO+"b"), folderDetailText},
		{"empty quotes", "\"\"", folderDetailEmpty},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := typedRig(t, c.in+"\n")
			got, code, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS, cwd: root}, "alpha", nil, r.stderr)
			if ok || code != ExitFailure || got != "" {
				t.Fatalf("got %q, %d, %v", got, code, ok)
			}
			if !strings.HasPrefix(r.stderr.String(), "repops delete: the destination folder \"") ||
				!strings.Contains(r.stderr.String(), c.detail) ||
				!strings.Contains(r.stderr.String(), "Nothing was copied, deleted or created.") {
				t.Fatalf("stderr %q", r.stderr)
			}
			if lines := strings.Count(r.stderr.String(), "\n"); lines != 1 {
				t.Fatalf("%d lines, want one", lines)
			}
			assertNoHidden(t, "stderr", r.stderr.String())
			if strings.Contains(r.stderr.String(), "cancelled") {
				t.Fatal("an unusable folder is not a cancel")
			}
			if got := listNames(t, root); strings.Join(got, "|") != "afile" {
				t.Fatalf("created %q", got)
			}
			// Exit 1 discards once more, like every ending (plus the one before the prompt).
			if r.log.discards() != 2 {
				t.Fatalf("%d discards", r.log.discards())
			}
		})
	}
}

// QA-S5-8: the command's own folder messages are fixed English; the text of an
// operating system error is never shown.
func TestFolderMessagesAreFixedEnglish(t *testing.T) {
	root := t.TempDir()
	for _, in := range []string{filepath.Join(root, "x", "y"), filepath.Join(root, "x", "y") + "\"", "a:b", "CON"} {
		r := typedRig(t, in+"\n")
		chooseFolder(context.Background(), r.p, folderEnv{goos: "windows", cwd: root}, "a", nil, r.stderr)
		for _, bad := range []string{"cannot find", "no such file", "O sistema", "Access is denied", "errno", "GetFileAttributes", "CreateFile"} {
			if strings.Contains(strings.ToLower(r.stderr.String()), strings.ToLower(bad)) {
				t.Errorf("an operating system message shows in %q", r.stderr)
			}
		}
	}
}

func TestChooseFolderSanitizesAndRedactsTheFolderInMessages(t *testing.T) { // AC-31
	root := t.TempDir()
	const secret = "SENTINEL-ACCESS-FOLDER-TOKEN"
	in := filepath.Join(root, "no", secret, "a"+hRLO+hZWSP)
	r := typedRig(t, in+"\n")
	_, code, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS, cwd: root}, "a", []string{secret}, r.stderr)
	if ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
	if strings.Contains(r.stderr.String(), secret) || !strings.Contains(r.stderr.String(), "[REDACTED]") {
		t.Fatalf("stderr %q", r.stderr)
	}
	// A control character is refused, and what is shown is its visible escape.
	r = typedRig(t, "a"+string(rune(0x1b))+"[2J\r\nfake"+"\n")
	chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS, cwd: root}, "a", nil, r.stderr)
	assertNoHidden(t, "stderr", strings.TrimSuffix(r.stderr.String(), "\n"))
	if !strings.Contains(r.stderr.String(), `\x1b`) {
		t.Fatalf("no visible escape: %q", r.stderr)
	}
}

func TestChooseFolderCancels(t *testing.T) { // AC-06/AC-07: no re-ask
	over := strings.Repeat("x", 4096) + "\n"
	for name, in := range map[string]string{"empty": "\n", "white space": "  \r\n", "end of input": "",
		"too long": over, "too long with the folder first": strings.Repeat(" ", 4095) + "x\n"} {
		t.Run(name, func(t *testing.T) {
			r := typedRig(t, in)
			_, code, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, "a", nil, r.stderr)
			if ok || code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
				t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
			}
			if strings.Count(r.log.text(), promptFolder) != 1 {
				t.Fatalf("the folder prompt must not be asked again: %q", r.log.text())
			}
		})
	}
}

func TestChooseFolderTerminalFailureIsExit1(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.readErr = errors.New("SENTINEL-READ-ERROR")
	if _, code, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, "a", nil, r.stderr); ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
	if strings.Contains(r.stderr.String(), "SENTINEL") || !strings.Contains(r.stderr.String(), msgDeleteTerminalFail) {
		t.Fatalf("stderr %q", r.stderr)
	}
}

// AC-13: a signal at the folder prompt, and during the validation: it wins over
// a validation result, whichever it is, and nothing remains.
func TestChooseFolderSignals(t *testing.T) {
	t.Run("while waiting", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int, 1)
		go func() {
			_, code, _ := chooseFolder(ctx, r.p, folderEnv{goos: runtime.GOOS}, "a", nil, r.stderr)
			done <- code
		}()
		r.in.waitBlocked(t)
		cancel()
		if code := <-done; code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
			t.Fatalf("exit %d, stderr %q", code, r.stderr)
		}
	})
	root := t.TempDir()
	file := filepath.Join(root, "afile")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "gh")
	// The signal arrives with the answer (nothing can be ordered earlier): the
	// result is a cancel, not the failed check and not a success.
	for name, c := range map[string]struct {
		in  string
		env folderEnv
	}{
		"a failing check (a file)":     {file, folderEnv{goos: runtime.GOOS}},
		"a failing check (no parent)":  {filepath.Join(root, "p", "q"), folderEnv{goos: runtime.GOOS}},
		"a failing check (a name)":     {`C:\CON`, folderEnv{goos: "windows"}},
		"a succeeding check (missing)": {missing, folderEnv{goos: runtime.GOOS}},
		"a succeeding check (exists)":  {root, folderEnv{goos: runtime.GOOS}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			ctx := newArmedCtx()
			r.in.onNewline = ctx.arm
			r.in.feed(c.in + "\n")
			got, code, ok := chooseFolder(ctx, r.p, c.env, "a", nil, r.stderr)
			if ok || code != ExitCancelled || got != "" || r.stderr.String() != deleteCancelLine+"\n" {
				t.Fatalf("got %q, %d, %v, %q: a signal wins over a validation result", got, code, ok, r.stderr)
			}
		})
	}
	if got := listNames(t, root); strings.Join(got, "|") != "afile" {
		t.Fatalf("a cancelled validation left %q", got)
	}
}

// The signal arrives while the checks run, after the answer was accepted: the
// check file is removed and the run cancels (AC-13).
func TestChooseFolderSignalDuringTheChecksCancelsAfterTheCheckFileIsRemoved(t *testing.T) {
	dir := t.TempDir()
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	r.in.feed(dir + "\n")
	env := folderEnv{goos: runtime.GOOS, removeFile: func(p string) error {
		cancel() // the signal arrives between the creation and the removal
		return removeFileOnly(p)
	}}
	_, code, ok := chooseFolder(ctx, r.p, env, "a", nil, r.stderr)
	if ok || code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
		t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
	}
	if got := listNames(t, dir); len(got) != 0 {
		t.Fatalf("a probe remains: %q", got)
	}
	// The same for a missing folder: the folder created by the check is gone.
	missing := filepath.Join(dir, "gh")
	r2 := newPromptRig(t, true)
	ctx2, cancel2 := context.WithCancel(context.Background())
	r2.in.feed(missing + "\n")
	env2 := folderEnv{goos: runtime.GOOS, removeDir: func(p string) error {
		cancel2()
		return removeDirOnly(p)
	}}
	if _, code, ok := chooseFolder(ctx2, r2.p, env2, "a", nil, r2.stderr); ok || code != ExitCancelled {
		t.Fatalf("got %d, %v", code, ok)
	}
	if got := listNames(t, dir); len(got) != 0 {
		t.Fatalf("the check folder remains: %q", got)
	}
}

// AC-08 through the prompt: the longest name is used, not the first; no check off Windows.
func TestChooseFolderUsesTheLongestName(t *testing.T) {
	dir := t.TempDir()
	short := "a"
	pad := 220 - len(winJoin(dir, incompleteSuffix))
	if pad < 2 {
		t.Skip("temporary path too long for this test")
	}
	exact := strings.Repeat("b", pad)
	env := folderEnv{goos: "windows", join: winJoin}
	for name, c := range map[string]struct {
		longest string
		ok      bool
	}{
		"exactly 220":       {exact, true},
		"221":               {exact + "b", false},
		"longest not first": {longestName([]model.RepoSnapshot{{Name: short}, {Name: exact + "bb"}, {Name: "ccc"}}), false},
	} {
		t.Run(name, func(t *testing.T) {
			r := typedRig(t, dir+"\n")
			_, code, ok := chooseFolder(context.Background(), r.p, env, c.longest, nil, r.stderr)
			if ok != c.ok || (!ok && (code != ExitFailure || !strings.Contains(r.stderr.String(), "limit 220 bytes"))) {
				t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
			}
		})
	}
	r := typedRig(t, dir+"\n")
	if _, _, ok := chooseFolder(context.Background(), r.p, folderEnv{goos: "linux", join: winJoin}, strings.Repeat("z", 500), nil, r.stderr); !ok {
		t.Fatalf("no length check applies off Windows: %q", r.stderr)
	}
}

// --- names that cannot be copied (AC-37) -------------------------------------

func TestRefuseIncompleteSuffix(t *testing.T) {
	mk := func(names ...string) []model.RepoSnapshot {
		var out []model.RepoSnapshot
		for i, n := range names {
			out = append(out, snap(int64(i+1), n, "PRIVATE", false, false))
		}
		return out
	}
	t.Run("both casings, either order, with and without alpha", func(t *testing.T) {
		for _, names := range [][]string{
			{"alpha.repops-incomplete"}, {"ALPHA.Repops-Incomplete"}, {"alpha", "alpha.repops-incomplete"},
			{"alpha.repops-incomplete", "alpha"}, {"alpha", "ALPHA.Repops-Incomplete", "beta"},
			{".repops-incomplete"}, {"x.REPOPS-INCOMPLETE"},
		} {
			r := newPromptRig(t, true)
			code, refused := refuseIncompleteSuffix(r.p, mk(names...), nil, r.stderr)
			if !refused || code != ExitFailure {
				t.Fatalf("%q: got %d, %v", names, code, refused)
			}
			out := r.stderr.String()
			n := 0
			for _, name := range names {
				if hasIncompleteSuffix(name) {
					n++
					if !strings.Contains(out, "owner/"+name+" cannot be copied") {
						t.Errorf("%q: %q is not named in %q", names, name, out)
					}
				}
			}
			if strings.Count(out, "\n") != n {
				t.Errorf("%q: %d lines, want one per refused repository:\n%s", names, strings.Count(out, "\n"), out)
			}
			if !strings.Contains(out, "nocopy") || !strings.Contains(out, "Nothing was copied, deleted or created.") {
				t.Errorf("no next step in %q", out)
			}
			if strings.Contains(out, "owner/alpha cannot") || strings.Contains(out, "owner/beta cannot") {
				t.Errorf("a usable name is refused: %q", out)
			}
			if r.log.text() != "" {
				t.Errorf("standard output %q", r.log.text())
			}
		}
	})
	t.Run("names that do not end with the suffix are not refused", func(t *testing.T) {
		long := string(rune(0x17f)) // long s: folds to "s" under Unicode, never under the ASCII rule
		for _, n := range []string{"alpha", "alpha.repops-incomplete.x", "repops-incomplete", "alpha.repops-incompleteX",
			"alpha.repop" + long + "-incomplete", "alpha.repops_incomplete", "alpha.repops-incomplet"} {
			r := newPromptRig(t, true)
			if code, refused := refuseIncompleteSuffix(r.p, mk(n), nil, r.stderr); refused {
				t.Errorf("%q refused with %d", n, code)
			}
		}
	})
	t.Run("one line each and hostile text", func(t *testing.T) {
		r := newPromptRig(t, true)
		items := []model.RepoSnapshot{{ID: 1, Owner: "ow" + hRLO, Name: "x\n" + hESC + "[2J.repops-incomplete"}}
		refuseIncompleteSuffix(r.p, items, nil, r.stderr)
		if strings.Count(r.stderr.String(), "\n") != 1 {
			t.Fatalf("%q", r.stderr)
		}
		assertNoHidden(t, "stderr", strings.TrimSuffix(r.stderr.String(), "\n"))
	})
}

// --- the git check -----------------------------------------------------------

type hookGit struct {
	err    error
	onCall func()
	calls  int
}

func (g *hookGit) CheckGit(context.Context) error {
	g.calls++
	if g.onCall != nil {
		g.onCall()
	}
	return g.err
}

func TestCheckGit(t *testing.T) { // AC-09 (the command's side), AC-13
	for name, err := range map[string]error{"missing": ports.ErrGitMissing, "too old": &ports.GitTooOldError{Found: "2.31"},
		"wrapped": fmt.Errorf("x: %w", ports.ErrGitMissing), "any other": errors.New("SENTINEL-GIT-ERROR")} {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			g := &testfakes.GitCheck{Err: err}
			code, ok := checkGit(context.Background(), g, r.p, r.stderr)
			if ok || code != ExitFailure {
				t.Fatalf("got %d, %v", code, ok)
			}
			out := r.stderr.String()
			if !strings.Contains(out, "2.32") || !strings.Contains(out, "nothing was changed") ||
				strings.Count(out, "\n") != 1 || strings.Contains(out, "SENTINEL") {
				t.Fatalf("stderr %q", out)
			}
		})
	}
	r := newPromptRig(t, true)
	g := &testfakes.GitCheck{}
	if code, ok := checkGit(context.Background(), g, r.p, r.stderr); !ok || code != ExitSuccess || g.Calls() != 1 || r.stderr.Len() != 0 {
		t.Fatalf("got %d, %v, calls %d", code, ok, g.Calls())
	}
	if code, ok := checkGit(context.Background(), nil, r.p, r.stderr); ok || code != ExitFailure ||
		!strings.Contains(r.stderr.String(), crashMessage) {
		t.Fatalf("a nil check is a programming error: %d, %v", code, ok)
	}
}

func TestCheckGitSignals(t *testing.T) { // AC-13: an interrupt is never "git missing"
	for name, err := range map[string]error{"nil": nil, "missing": ports.ErrGitMissing, "context error": context.Canceled,
		"too old": &ports.GitTooOldError{Found: "2.1"}} {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			ctx, cancel := context.WithCancel(context.Background())
			g := &hookGit{err: err, onCall: cancel}
			code, ok := checkGit(ctx, g, r.p, r.stderr)
			if ok || code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
				t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
			}
			if strings.Contains(r.stderr.String(), "git") {
				t.Fatalf("an interrupted check reported as git: %q", r.stderr)
			}
		})
	}
}

// --- steps 7 to 8 together (AC-06, AC-12, AC-13, AC-37) ----------------------

func f5Items() []model.RepoSnapshot {
	return []model.RepoSnapshot{snap(1, "alpha", "PRIVATE", false, false), snap(2, "beta", "PUBLIC", false, false),
		snap(3, "gamma", "PRIVATE", true, false), snap(4, "delta", "PUBLIC", false, true), snap(5, "epsilon", "PRIVATE", false, false)}
}

func TestAskDeleteOperationNoCopyNeverAsksForAFolderOrCallsGit(t *testing.T) {
	r := typedRig(t, "NoCopy\n")
	git := &testfakes.GitCheck{}
	op, code, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
	if !ok || code != ExitSuccess || op != plan.Delete() {
		t.Fatalf("got %v, %d, %v", op, code, ok)
	}
	if strings.Contains(r.log.text(), promptFolder) || git.Calls() != 0 {
		t.Fatalf("a folder was asked or git was called: %q, %d calls", r.log.text(), git.Calls())
	}
	// "nocopy" with a name that ends with the suffix: deletable, as any other (AC-37).
	r = typedRig(t, "nocopy\n")
	items := append(f5Items(), snap(9, "alpha.repops-incomplete", "PRIVATE", false, false))
	if op, _, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, items, git, nil, r.stderr); !ok || op != plan.Delete() {
		t.Fatalf("got %v, %v", op, ok)
	}
	if git.Calls() != 0 || r.stderr.Len() != 0 {
		t.Fatal("git was called or something was printed")
	}
}

func TestAskDeleteOperationCopyAsksTheFolderThenChecksGit(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "backups gh") // with a space
	r := typedRig(t, "copy\n\""+dest+"\"\n")
	git := &testfakes.GitCheck{}
	op, code, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
	if !ok || code != ExitSuccess || op != plan.DeleteWithCopy(dest) || op.Folder() != dest {
		t.Fatalf("got %v, %d, %v", op, code, ok)
	}
	if git.Calls() != 1 {
		t.Fatalf("%d git checks, want one", git.Calls())
	}
	if got := listNames(t, root); len(got) != 0 {
		t.Fatalf("nothing may be created: %q", got)
	}
	out := r.log.text()
	if strings.Index(out, promptCopyChoice) > strings.Index(out, promptFolder) || strings.Count(out, promptFolder) != 1 {
		t.Fatalf("the folder prompt comes only after the choice: %q", out)
	}
}

func TestAskDeleteOperationOrderOfTheFailures(t *testing.T) {
	root := t.TempDir()
	t.Run("suffix refusal comes before the folder prompt and git", func(t *testing.T) {
		r := typedRig(t, "copy\n"+root+"\n")
		git := &testfakes.GitCheck{}
		items := append(f5Items(), snap(9, "ALPHA.Repops-Incomplete", "PRIVATE", false, false))
		_, code, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, items, git, nil, r.stderr)
		if ok || code != ExitFailure || strings.Contains(r.log.text(), promptFolder) || git.Calls() != 0 {
			t.Fatalf("got %d, %v, %q, %d git calls", code, ok, r.log.text(), git.Calls())
		}
		if strings.Contains(r.stderr.String(), "cancelled") {
			t.Fatal("not a cancel")
		}
	})
	t.Run("an unusable folder comes before git", func(t *testing.T) {
		r := typedRig(t, "copy\n"+filepath.Join(root, "x", "y")+"\n")
		git := &testfakes.GitCheck{}
		_, code, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
		if ok || code != ExitFailure || git.Calls() != 0 {
			t.Fatalf("got %d, %v, %d git calls", code, ok, git.Calls())
		}
	})
	t.Run("git failure ends with exit 1 and nothing created", func(t *testing.T) {
		r := typedRig(t, "copy\n"+filepath.Join(root, "gh")+"\n")
		git := &testfakes.GitCheck{Err: ports.ErrGitMissing}
		_, code, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
		if ok || code != ExitFailure || git.Calls() != 1 {
			t.Fatalf("got %d, %v, %d", code, ok, git.Calls())
		}
		if got := listNames(t, root); len(got) != 0 {
			t.Fatalf("created %q", got)
		}
	})
	t.Run("a typo at the choice never asks for a folder", func(t *testing.T) {
		r := typedRig(t, "yes\n1\n"+strings.Repeat("x", 4097)+"\nnocopy\n")
		op, _, ok := askDeleteOperation(context.Background(), r.p, folderEnv{goos: runtime.GOOS}, f5Items(), &testfakes.GitCheck{}, nil, r.stderr)
		if !ok || op != plan.Delete() || strings.Count(r.log.text(), msgCopyChoiceInvalid) != 3 || strings.Contains(r.log.text(), promptFolder) {
			t.Fatalf("got %v, %v, %q", op, ok, r.log.text())
		}
	})
}

// AC-12 (2): the paste "copy\nC:\tmp\n4\n" at the copy choice. The choice takes
// copy; the folder line and 4 are discarded before the folder prompt is written;
// the folder prompt waits.
func TestAskDeleteOperationPasteAtTheCopyChoice(t *testing.T) {
	r := newPromptRig(t, true)
	r.clear = true
	ctx := context.Background()
	type res struct {
		op   plan.Operation
		code int
		ok   bool
	}
	done := make(chan res, 1)
	dest := t.TempDir()
	git := &testfakes.GitCheck{}
	go func() {
		op, code, ok := askDeleteOperation(ctx, r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
		done <- res{op, code, ok}
	}()
	r.in.waitBlocked(t) // the choice prompt is displayed; now the paste arrives
	r.in.feed("copy\n" + dest + "\n4\n")
	// The folder prompt is written after a discard that drops the rest of the paste, then waits.
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && !strings.Contains(r.log.text(), promptFolder); {
		time.Sleep(time.Millisecond)
	}
	if !strings.Contains(r.log.text(), promptFolder) {
		t.Fatal("the folder prompt was never written")
	}
	r.in.waitBlocked(t)
	select {
	case got := <-done:
		t.Fatalf("the run went on with the pasted lines: %+v", got)
	default:
	}
	if d := r.in.dropped(); len(d) < 2 || d[1] != dest+"\n4\n" {
		t.Fatalf("dropped %q: the folder line and 4 must be discarded before the folder prompt", d)
	}
	if git.Calls() != 0 {
		t.Fatal("git was checked before a folder was typed")
	}
	want := dest
	r.in.feed(want + "\n")
	got := <-done
	if !got.ok || got.op.Folder() != want {
		t.Fatalf("got %+v", got)
	}
}

func TestAskDeleteOperationSignalsAtEachStep(t *testing.T) { // AC-13
	t.Run("before the choice", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, code, ok := askDeleteOperation(ctx, r.p, folderEnv{goos: runtime.GOOS}, f5Items(), &testfakes.GitCheck{}, nil, r.stderr)
		if ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
	t.Run("at the folder prompt", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		r.in.feed("copy\n")
		r.log.afterWrite = func(n int) {
			if strings.Contains(r.log.text(), promptFolder) {
				cancel()
			}
		}
		git := &testfakes.GitCheck{}
		_, code, ok := askDeleteOperation(ctx, r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
		if ok || code != ExitCancelled || git.Calls() != 0 {
			t.Fatalf("got %d, %v, %d git calls", code, ok, git.Calls())
		}
	})
	t.Run("during the git check", func(t *testing.T) {
		root := t.TempDir()
		r := typedRig(t, "copy\n"+root+"\n")
		ctx, cancel := context.WithCancel(context.Background())
		git := &hookGit{err: ports.ErrGitMissing, onCall: cancel}
		_, code, ok := askDeleteOperation(ctx, r.p, folderEnv{goos: runtime.GOOS}, f5Items(), git, nil, r.stderr)
		if ok || code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
			t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
		}
		if got := listNames(t, root); len(got) != 0 {
			t.Fatalf("left %q", got)
		}
	})
}

// QA-P5-13: a signal that arrives WHILE the checks run wins over a check that
// then fails: cancel with exit 4, not the unusable-folder message with exit 1.
func TestChooseFolderSignalDuringTheChecksWinsOverAFailingCheck(t *testing.T) {
	root := t.TempDir()
	cases := map[string]func(cancel func()) (string, folderEnv){
		"the length check": func(cancel func()) (string, folderEnv) {
			return root, folderEnv{goos: "windows", join: func(elem ...string) string {
				cancel()
				return winJoin(elem...) + strings.Repeat("x", 300)
			}}
		},
		"the check file cannot be removed": func(cancel func()) (string, folderEnv) {
			return root, folderEnv{goos: runtime.GOOS, removeFile: func(string) error {
				cancel()
				return errors.New("denied")
			}}
		},
		"the check folder cannot be removed": func(cancel func()) (string, folderEnv) {
			return filepath.Join(root, "gh"), folderEnv{goos: runtime.GOOS, removeDir: func(p string) error {
				cancel()
				return errors.New("denied")
			}}
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			dir, env := mk(cancel)
			r := newPromptRig(t, true)
			r.in.feed(dir + "\n")
			got, code, ok := chooseFolder(ctx, r.p, env, "a", nil, r.stderr)
			if ok || code != ExitCancelled || got != "" || r.stderr.String() != deleteCancelLine+"\n" {
				t.Fatalf("got %q, %d, %v, %q: a signal wins over a failing check", got, code, ok, r.stderr)
			}
		})
	}
}
