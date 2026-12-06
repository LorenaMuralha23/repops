package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

// runCLI runs the dispatcher with the given command table and captures both streams.
func runCLI(t *testing.T, cmds []command, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(context.Background(), args, &out, &errOut, cmds)
	return code, out.String(), errOut.String()
}

// testDeps wires the commands to an empty in-memory store, never the real keychain.
func testDeps() Deps {
	return Deps{Store: testfakes.NewStore(), GOOS: "windows"}
}

func TestHelpExitsZeroOnStdout(t *testing.T) {
	cases := [][]string{
		{"help"},
		{"-h"},
		{"--help"},
		{"-help"},
		{"help", "login"},
		{"help", "logout"},
		{"login", "-h"},
		{"logout", "--help"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), args...)
			if code != ExitSuccess {
				t.Fatalf("exit = %d, want %d", code, ExitSuccess)
			}
			if stdout == "" {
				t.Fatal("help text missing on stdout")
			}
			if stderr != "" {
				t.Fatalf("unexpected stderr: %q", stderr)
			}
		})
	}
}

func TestTopLevelHelpListsCommands(t *testing.T) {
	_, stdout, _ := runCLI(t, defaultCommands(testDeps()), "help")
	for _, want := range []string{"Usage:", "repops <command>", "login", "logout", "help", `repops help <command>`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("top-level help does not contain %q:\n%s", want, stdout)
		}
	}
}

func TestCommandHelpDescribesCommand(t *testing.T) {
	_, login, _ := runCLI(t, defaultCommands(testDeps()), "help", "login")
	for _, want := range []string{"repops login", "repo", "keychain"} {
		if !strings.Contains(login, want) {
			t.Errorf("login help does not contain %q:\n%s", want, login)
		}
	}
	_, logout, _ := runCLI(t, defaultCommands(testDeps()), "help", "logout")
	for _, want := range []string{"repops logout", "https://github.com/settings/applications"} {
		if !strings.Contains(logout, want) {
			t.Errorf("logout help does not contain %q:\n%s", want, logout)
		}
	}
}

func TestUsageErrorsExitTwoOnStderr(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		message string
	}{
		{"no arguments", nil, "no command given"},
		{"unknown command", []string{"frobnicate"}, `unknown command "frobnicate"`},
		{"unknown top-level flag", []string{"--verbose"}, `unknown flag "--verbose"`},
		{"unknown command flag", []string{"login", "--force"}, "flag provided but not defined"},
		{"extra argument", []string{"login", "extra"}, `unexpected argument "extra"`},
		{"help for unknown command", []string{"help", "frobnicate"}, `unknown command "frobnicate"`},
		{"help with two topics", []string{"help", "login", "logout"}, `unexpected argument "logout"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), tc.args...)
			if code != ExitUsage {
				t.Fatalf("exit = %d, want %d", code, ExitUsage)
			}
			if stdout != "" {
				t.Fatalf("unexpected stdout: %q", stdout)
			}
			if !strings.Contains(stderr, tc.message) {
				t.Errorf("stderr does not contain %q:\n%s", tc.message, stderr)
			}
			if !strings.Contains(stderr, "Usage:") {
				t.Errorf("stderr has no usage text:\n%s", stderr)
			}
		})
	}
}

// rawControls are characters NFR-08 names: ESC (C0), CR, a C1 control (U+009B,
// CSI) and a bidi override (U+202E). None may reach the terminal raw.
const rawControls = "\x1b\r\u009b\u202e"

// QA-V03: unknown-command path (quote()).
func TestUsageErrorQuotesControlCharacters(t *testing.T) {
	code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), "bad\x1b[31m\u009b\u202ecmd\r\n")
	if code != ExitUsage {
		t.Fatalf("exit = %d, want %d", code, ExitUsage)
	}
	if stdout != "" {
		t.Fatalf("unexpected stdout: %q", stdout)
	}
	if strings.ContainsAny(stderr, rawControls) {
		t.Fatalf("raw control characters echoed to the terminal: %q", stderr)
	}
	firstLine, _, _ := strings.Cut(stderr, "\n")
	for _, escaped := range []string{`\x1b`, `\u009b`, `\u202e`, `\r`, `\n`} {
		if !strings.Contains(firstLine, escaped) {
			t.Errorf("error line does not show %s escaped: %q", escaped, firstLine)
		}
	}
}

// QA-V01: flag-error path (escape()).
func TestFlagErrorEscapesControlCharacters(t *testing.T) {
	code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), "login", "--x\x1b[2J\u009b\u202ey")
	if code != ExitUsage {
		t.Fatalf("exit = %d, want %d", code, ExitUsage)
	}
	if stdout != "" {
		t.Fatalf("unexpected stdout: %q", stdout)
	}
	if strings.ContainsAny(stderr, rawControls) {
		t.Fatalf("raw control characters echoed to the terminal: %q", stderr)
	}
	firstLine, _, _ := strings.Cut(stderr, "\n")
	for _, escaped := range []string{`\x1b`, `\u009b`, `\u202e`} {
		if !strings.Contains(firstLine, escaped) {
			t.Errorf("flag error does not show %s escaped: %q", escaped, firstLine)
		}
	}
}

// QA-V02: "<cmd> -h" prints that command's help, identical to "help <cmd>".
func TestCommandHelpFlagEqualsHelpCommand(t *testing.T) {
	for _, name := range []string{"login", "logout"} {
		_, viaHelp, _ := runCLI(t, defaultCommands(testDeps()), "help", name)
		for _, flag := range []string{"-h", "--help", "-help"} {
			code, viaFlag, _ := runCLI(t, defaultCommands(testDeps()), name, flag)
			if code != ExitSuccess || viaFlag != viaHelp {
				t.Errorf("%s %s: exit %d, output differs from \"help %s\":\n%s", name, flag, code, name, viaFlag)
			}
			if !strings.HasPrefix(viaFlag, "Usage:\n  repops "+name+"\n") {
				t.Errorf("%s %s does not start with its own usage line:\n%s", name, flag, viaFlag)
			}
		}
	}
}

// QA-V04 (DEV decision): "help -h" / "help --help" show the top-level help and
// exit 0, like "repops -h"; any other flag after "help" stays a usage error.
func TestHelpHelpFlagShowsTopLevelHelp(t *testing.T) {
	_, top, _ := runCLI(t, defaultCommands(testDeps()), "help")
	for _, flag := range []string{"-h", "--help", "-help"} {
		code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), "help", flag)
		if code != ExitSuccess || stdout != top || stderr != "" {
			t.Errorf("help %s: exit %d, stdout equals top-level help: %v, stderr %q", flag, code, stdout == top, stderr)
		}
	}
	if code, _, _ := runCLI(t, defaultCommands(testDeps()), "help", "-x"); code != ExitUsage {
		t.Errorf("help -x: exit %d, want %d", code, ExitUsage)
	}
}

// Until slices 4-5 land, login must fail visibly, never report success.
func TestNotImplementedCommandsFailWithoutFakingSuccess(t *testing.T) {
	for _, name := range []string{"login"} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, defaultCommands(testDeps()), name)
			if code != ExitFailure {
				t.Fatalf("exit = %d, want %d", code, ExitFailure)
			}
			if stdout != "" {
				t.Fatalf("unexpected stdout: %q", stdout)
			}
			if !strings.Contains(stderr, "not implemented yet") {
				t.Errorf("stderr does not say the command is not implemented:\n%s", stderr)
			}
			for _, forbidden := range []string{"connected as", "logged out", "removed"} {
				if strings.Contains(strings.ToLower(stderr), forbidden) {
					t.Errorf("stderr suggests success (%q):\n%s", forbidden, stderr)
				}
			}
		})
	}
}

func TestCommandErrorCodeIsReturned(t *testing.T) {
	cmds := []command{{
		name:    "cancel",
		summary: "test command",
		help:    "test",
		run: func(context.Context, io.Writer, io.Writer) int {
			return ExitCancelled
		},
	}}
	if code, _, _ := runCLI(t, cmds, "cancel"); code != ExitCancelled {
		t.Fatalf("exit = %d, want %d", code, ExitCancelled)
	}
}

// ADR-0008 item 3 (pre-confirmation case, D-035): a crash exits 1 with a short
// error, no stack trace and never the panic value (which could hold a secret).
func TestCrashHandlerExitsOneWithoutStackOrPanicValue(t *testing.T) {
	const sentinel = "gho_SENTINEL_d41d8cd98f00b204e9800998ecf8427e"
	panics := []any{sentinel, struct{ Token string }{sentinel}, errorString(sentinel)}
	for _, value := range panics {
		cmds := []command{{
			name:    "boom",
			summary: "test command",
			help:    "test",
			run: func(context.Context, io.Writer, io.Writer) int {
				panic(value)
			},
		}}
		code, stdout, stderr := runCLI(t, cmds, "boom")
		if code != ExitFailure {
			t.Fatalf("exit = %d, want %d", code, ExitFailure)
		}
		if !strings.Contains(stderr, "internal error") {
			t.Errorf("stderr has no short error:\n%s", stderr)
		}
		for _, leak := range []string{sentinel, "SENTINEL", "goroutine", "panic", ".go:"} {
			if strings.Contains(stdout+stderr, leak) {
				t.Errorf("output contains %q:\nstdout=%q\nstderr=%q", leak, stdout, stderr)
			}
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

func TestExitCodesMatchADR0008(t *testing.T) {
	want := map[string][2]int{
		"success":   {ExitSuccess, 0},
		"failure":   {ExitFailure, 1},
		"usage":     {ExitUsage, 2},
		"partial":   {ExitPartial, 3},
		"cancelled": {ExitCancelled, 4},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s = %d, want %d", name, pair[0], pair[1])
		}
	}
}
