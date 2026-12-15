package cli

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Shell tests of UC-06 plan section 7.1. Each generated command is run in a
// real shell, with "git" replaced by a native executable (a copy of the test
// binary, not a script shim, which would expand the text again) that prints
// each argument it receives in base64. The argument must equal the path byte
// for byte, and nothing else may run. A shell that is not installed is skipped
// and shows as skipped in the output (not verified).

// argvHelperEnv makes the test binary act as the "git" helper.
const argvHelperEnv = "REPOPS_TEST_ARGV_HELPER"

// runArgvHelper prints every argument in base64, one per line.
func runArgvHelper() int {
	for _, a := range os.Args[1:] {
		fmt.Println(base64.StdEncoding.EncodeToString([]byte(a)))
	}
	return 0
}

// shellEnv is a place with the helper installed as "git", an empty working
// folder, and the environment to run it.
type shellEnv struct {
	bin, work string
	env       []string
}

func newShellEnv(t *testing.T) shellEnv {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin, work := filepath.Join(dir, "bin"), filepath.Join(dir, "work")
	for _, d := range []string{bin, work} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(filepath.Join(bin, name), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), argvHelperEnv+"=1",
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		// Git's sh must not rewrite arguments that look like paths.
		"MSYS_NO_PATHCONV=1", "MSYS2_ARG_CONV_EXCL=*")
	return shellEnv{bin: bin, work: work, env: env}
}

// wantArgs are the arguments git must receive from each of the three commands.
func wantArgs(path string) [][]string {
	return [][]string{
		{"clone", path, "NEW_FOLDER"},
		{"--git-dir=" + path, "push", "NEW_REMOTE_URL", "--all"},
		{"--git-dir=" + path, "push", "NEW_REMOTE_URL", "--tags"},
	}
}

// flatten joins the arguments of consecutive invocations, as the helper prints
// them.
func flatten(calls [][]string) []string {
	var all []string
	for _, c := range calls {
		all = append(all, c...)
	}
	return all
}

// commandLines are the three generated commands for a path, built the way
// restoreLines builds them. The path and the --git-dir token must get the same
// quote kind (D-9: the decision is made on the path).
func commandLines(t *testing.T, goos, path string) ([]string, quoteKind) {
	t.Helper()
	quoted, kind := quotePath(goos, path, sanitizing(path))
	gitDir, gkind := quoteGitDir(goos, path, sanitizing(path))
	if kind != gkind {
		t.Errorf("%q: path kind %d, --git-dir kind %d", path, kind, gkind)
	}
	return restoreCommands(quoted, gitDir), kind
}

// received decodes the helper's output. A line that is not base64 (for
// example the output of an injected command) is returned as it is, marked.
func received(out string) []string {
	var args []string
	for _, l := range strings.Fields(out) {
		b, err := base64.StdEncoding.DecodeString(l)
		if err != nil {
			args = append(args, "NOT-HELPER-OUTPUT:"+l)
			continue
		}
		args = append(args, string(b))
	}
	return args
}

// runShell runs cmd and compares what the helper received with want.
func runShell(t *testing.T, env shellEnv, cmd *exec.Cmd, want []string) {
	t.Helper()
	cmd.Dir, cmd.Env = env.work, env.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Errorf("shell failed: %v\nstdout: %q\nstderr: %q", err, stdout.String(), stderr.String())
		return
	}
	got := received(stdout.String())
	if len(got) != len(want) {
		t.Errorf("git received %q; want %q (stderr %q)", got, want, stderr.String())
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("argument %d: git received %q (% x); want %q (% x)", i, got[i], got[i], want[i], want[i])
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr: %q", stderr.String())
	}
	if entries, _ := os.ReadDir(env.work); len(entries) != 0 {
		t.Errorf("something created files in the working folder: %v", entries)
	}
}

// hostilePOSIX are absolute paths a shell could misread.
func hostilePOSIX() []string {
	q := func(r rune) string { return string(r) }
	paths := []string{
		"/backups/plain", "/backups/with space", "/backups/two  spaces",
		"/backups/-rf", "/backups/--help", "/backups/a$HOME", "/backups/$(echo INJECTED)",
		"/backups/a`echo INJECTED`b", "/backups/100%", "/backups/%PATH%", "/backups/a&b", "/backups/a;b",
		"/backups/a(b)", "/backups/a|b", "/backups/a^b", "/backups/a!b", "/backups/a>b", "/backups/a<b",
		"/backups/a*b?c[d]", "/backups/~", "/backups/#x", `/backups/a\b`, `/backups/a\'b`, "/backups/{a,b}",
		`/backups/a\\b`, `/backups/a\\`, `/backups/\\\\x`,
		"/backups/a'b", "/backups/'", "/backups/''", "/backups/a'; echo INJECTED; '",
		"/backups/a' && echo INJECTED && 'b", `/backups/a" ; echo INJECTED ; "b`, `/backups/"`,
		"/backups/" + q(0x201c) + "; echo INJECTED; " + q(0x201d),
	}
	for _, r := range append(append([]rune{}, psSingle...), psDouble...) {
		paths = append(paths, "/backups/x"+q(r)+"; echo INJECTED; "+q(r))
	}
	return append(paths, "/backups/"+q(0x201f), "/backups/caf\u00e9 \u4e2d")
}

// The POSIX form, in the system's sh (Git's sh on Windows). Limitation: Git
// Bash is also a shell a Windows user may paste the double-quoted form into;
// there a UNC path loses a backslash and "!" can be expanded (QA-V96, plan 7.1).
func TestRestoreCommandsInPOSIXShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("not verified: sh is not installed")
	}
	env := newShellEnv(t)
	for _, p := range hostilePOSIX() {
		lines, kind := commandLines(t, "linux", p)
		if kind != quotePOSIX {
			t.Errorf("%q: kind %d, want the POSIX form", p, kind)
			continue
		}
		for i, line := range lines {
			t.Run(fmt.Sprintf("%q/%d", p, i), func(t *testing.T) {
				// From a script file, not "sh -c": on Windows Git's sh parses a
				// command-line argument itself and collapses a double backslash
				// before the shell sees it (QA-V95).
				file := filepath.Join(filepath.Dir(env.work), "line.sh")
				if err := os.WriteFile(file, []byte(line+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				runShell(t, env, exec.Command(sh, filepath.ToSlash(file)), wantArgs(p)[i])
			})
		}
	}
}

// hostileWindows are absolute Windows paths and the form each must get.
func hostileWindows() (double, powershell []string) {
	q := func(r rune) string { return string(r) }
	double = []string{
		`C:\backups\plain`, `C:\backups\with space`, `C:\backups\two  spaces`, `C:\backups\-rf`,
		`C:\backups\a&b`, `C:\backups\a & echo INJECTED & b`, `C:\backups\a;b`, `C:\backups\a(b)`,
		`C:\backups\a)b`, `C:\backups\a^b`, `C:\backups\a!b`, `C:\backups\a,b=c`, `C:\backups\a|b`,
		`C:\backups\a>b`, `C:\backups\a<b`, `C:\backups\a@b#c{d}`, `C:\backups\a\b`, `D:/backups/slash path`,
		`\\server\share\unc path`, `C:\backups\a'b`, `C:\backups\a'; echo INJECTED; '`,
		`C:\backups\caf` + q(0xe9) + ` ` + q(0x4e2d), `C:\backups\a` + q(0x201f) + `b`,
	}
	for _, r := range []rune{0x2018, 0x2019, 0x201a, 0x201b} {
		double = append(double, `C:\backups\x`+q(r)+`; echo INJECTED; `+q(r), `C:\backups\x`+q(r)+` & echo INJECTED & `+q(r))
	}
	powershell = []string{
		`C:\backups\$HOME`, `C:\backups\$(echo INJECTED)`, `C:\backups\a$b c`, "C:\\backups\\a`b", "C:\\backups\\a`nb",
		`C:\backups\%PATH%`, `C:\backups\100%`, `C:\backups\a%b%c d`,
		`C:\backups\a$'; echo INJECTED; '`,
		`C:\backups\a` + q(0x201c) + `; echo INJECTED; ` + q(0x201c), `C:\backups\a` + q(0x201d) + `; echo INJECTED; ` + q(0x201d),
		`C:\backups\a` + q(0x201e) + `; echo INJECTED; ` + q(0x201e),
		`C:\backups\a` + q(0x201c) + ` b ` + q(0x201d), `C:\backups\a` + q(0x201e) + `$HOME`,
		`C:\backups\$(echo INJECTED)` + q(0x2019), `\\server\share\a$b`,
	}
	for _, r := range psSingle {
		powershell = append(powershell, `C:\backups\x$`+q(r)+`; echo INJECTED; `+q(r),
			`C:\backups\x%`+q(r)+` & echo INJECTED & `+q(r), `C:\backups\`+q(r)+`$`+q(r)+q(r))
	}
	return double, powershell
}

// psCase is one path and the form it must get.
type psCase struct {
	path string
	kind quoteKind
}

// runPowerShell runs the commands of every case as the lines of one script file
// in program, with a marker line before each case, so that one process serves
// many paths. The file has a byte order mark so that Windows PowerShell 5.1
// reads it as UTF-8. A line that failed to run, or an injected command, shows
// as output that is not the helper's.
func runPowerShell(t *testing.T, program string, env shellEnv, cases []psCase) {
	t.Helper()
	var script []string
	for i, c := range cases {
		lines, kind := commandLines(t, "windows", c.path)
		if kind != c.kind {
			t.Errorf("%q: kind %d, want %d", c.path, kind, c.kind)
		}
		script = append(script, fmt.Sprintf("Write-Output 'MARK%d'", i))
		script = append(script, lines...)
	}
	file := filepath.Join(filepath.Dir(env.work), "lines.ps1")
	body := append([]byte{0xef, 0xbb, 0xbf}, []byte(strings.Join(script, "\r\n")+"\r\n")...)
	if err := os.WriteFile(file, body, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", file)
	cmd.Dir, cmd.Env = env.work, env.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Errorf("shell failed: %v\nstderr: %q", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr: %q", stderr.String())
	}
	chunks := map[int][]string{}
	current := -1
	for _, l := range strings.Fields(stdout.String()) {
		if n, ok := strings.CutPrefix(l, "MARK"); ok {
			if i, err := strconv.Atoi(n); err == nil {
				current = i
				continue
			}
		}
		chunks[current] = append(chunks[current], l)
	}
	for i, c := range cases {
		got := received(strings.Join(chunks[i], "\n"))
		want := flatten(wantArgs(c.path))
		if len(got) != len(want) {
			t.Errorf("%q: git received %q; want %q", c.path, got, want)
			continue
		}
		for j := range want {
			if got[j] != want[j] {
				t.Errorf("%q: argument %d: git received %q (% x); want %q (% x)", c.path, j, got[j], got[j], want[j], want[j])
			}
		}
	}
	if entries, _ := os.ReadDir(env.work); len(entries) != 0 {
		t.Errorf("something created files in the working folder: %v", entries)
	}
}

// The Windows forms, in PowerShell 7 and Windows PowerShell 5.1.
func TestRestoreCommandsInPowerShell(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("not verified: the Windows forms are run on Windows only")
	}
	double, powershell := hostileWindows()
	var cases []psCase
	for _, p := range double {
		cases = append(cases, psCase{p, quoteWindowsDouble})
	}
	for _, p := range powershell {
		cases = append(cases, psCase{p, quotePowerShell})
	}
	for _, program := range []string{"pwsh", "powershell"} {
		path, err := exec.LookPath(program)
		if err != nil {
			t.Run(program, func(t *testing.T) { t.Skip("not verified: " + program + " is not installed") })
			continue
		}
		t.Run(program, func(t *testing.T) { runPowerShell(t, path, newShellEnv(t), cases) })
	}
}

// The double-quoted Windows form, in cmd. Delayed expansion is off (cmd's own
// default); with it on, cmd would still expand "!" inside quotes (plan 7.1,
// a recorded limitation).
func TestRestoreCommandsInCmd(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("not verified: cmd exists on Windows only")
	}
	double, _ := hostileWindows()
	env := newShellEnv(t)
	for _, p := range double {
		lines, kind := commandLines(t, "windows", p)
		if kind != quoteWindowsDouble {
			t.Errorf("%q: kind %d, want the double-quoted form", p, kind)
			continue
		}
		for i, line := range lines {
			t.Run(fmt.Sprintf("%q/%d", p, i), func(t *testing.T) {
				runShell(t, env, cmdCommand(line), wantArgs(p)[i])
			})
		}
	}
}

// The shell tests must not be able to pass by accident: a deliberately broken
// quoting is caught (it would run the second command or change the argument).
func TestShellHarnessCatchesBrokenQuoting(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("not verified: sh is not installed")
	}
	env := newShellEnv(t)
	p := "/backups/a'; echo INJECTED; '"
	broken := "'" + p + "'" // the quote is not escaped
	cmd := exec.Command(sh, "-c", "git clone "+broken+" NEW_FOLDER")
	cmd.Dir, cmd.Env = env.work, env.env
	out, _ := cmd.Output()
	got := received(string(out))
	if len(got) == 3 && got[1] == p {
		t.Error("the harness accepted a broken quoting")
	}
}
