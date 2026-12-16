// Package cli is the RepOps command-line layer: argument parsing, help text,
// user messages and the mapping to exit status codes (ADR-0002, ADR-0008).
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// command is one subcommand. run receives already-validated arguments; the
// commands in this delivery take no flags and no positional arguments.
type command struct {
	name    string
	summary string // one line, shown in the top-level help
	help    string // body of "repops help <name>", without the usage line
	run     func(ctx context.Context, stdout, stderr io.Writer) int
}

// crashMessage is the only text printed when a panic is recovered. It never
// includes the panic value or a stack trace (ADR-0008 item 3, NFR-04): the
// value could carry a secret (NFR-01).
const crashMessage = "repops: internal error: RepOps stopped unexpectedly. " +
	"Please report this at https://github.com/LorenaMuralha23/repops/issues"

// Deps are the adapters the commands use. cmd/repops wires the real ones
// (ADR-0002); tests pass fakes.
type Deps struct {
	Store   ports.CredentialStore
	Gateway ports.GitHubGateway // used by login, list and select; logout never touches it (S-13)
	// Repositories is the single-repository half of the GitHub port, used by
	// visibility (UC-04 plan §4.2). cmd/repops passes the same client as
	// Gateway; nil is a programming error that visibility refuses with exit 1.
	Repositories ports.RepositoryGateway
	// Copier and Git are the local copy of "repops delete" (UC-05 plan §6, §16):
	// cmd/repops passes one gitcopy.New() value for both, as one GitHub client
	// serves Gateway and Repositories. nil is a programming error that delete
	// refuses with exit 1 before anything else.
	Copier ports.LocalCopier
	Git    ports.GitCheck
	GOOS   string // selects OS-specific instructions (e.g. manual credential removal)
	// Location is the local time zone for dates shown by list (UC-02 FR-06,
	// P-4); nil means time.Local. Tests inject a fixed zone because Go on
	// Windows ignores TZ.
	Location *time.Location
	// Terminal is the selection view's terminal (UC-03 P-2): OSTerminal in
	// production. The zero value is not interactive, so "repops select"
	// refuses to start (S-9).
	Terminal Terminal
}

// Run executes RepOps with the given arguments (without the program name) and
// returns the exit status code. It never calls os.Exit.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, deps Deps) int {
	return run(ctx, args, stdout, stderr, defaultCommands(deps))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, cmds []command) (code int) {
	// Crash handler (ADR-0008 item 3, D-024, D-035). Every command that exists
	// today runs before any confirmation, so a crash is always the
	// "before confirmation" case: short error, no report, exit 1. Outcome-based
	// classification (exit 1 or 3 with a partial report) arrives with the
	// batch executor (UC-06, #12).
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(stderr, crashMessage)
			code = ExitFailure
		}
	}()

	if len(args) == 0 {
		return usageError(stderr, cmds, nil, "no command given")
	}

	first := args[0]
	switch {
	case isHelpFlag(first):
		if len(args) > 1 {
			return usageError(stderr, cmds, nil, "unexpected argument "+quote(args[1]))
		}
		writeTopHelp(stdout, cmds)
		return ExitSuccess
	case first == "help":
		return runHelp(args[1:], stdout, stderr, cmds)
	case strings.HasPrefix(first, "-"):
		return usageError(stderr, cmds, nil, "unknown flag "+quote(first))
	}

	cmd := find(cmds, first)
	if cmd == nil {
		return usageError(stderr, cmds, nil, "unknown command "+quote(first))
	}

	fs := flag.NewFlagSet(cmd.name, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors and help are printed below, not by flag
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeCommandHelp(stdout, cmd)
			return ExitSuccess
		}
		return usageError(stderr, cmds, cmd, escape(err.Error()))
	}
	if fs.NArg() > 0 {
		return usageError(stderr, cmds, cmd, "unexpected argument "+quote(fs.Arg(0)))
	}
	return cmd.run(ctx, stdout, stderr)
}

func runHelp(topics []string, stdout, stderr io.Writer, cmds []command) int {
	switch len(topics) {
	case 0:
		writeTopHelp(stdout, cmds)
		return ExitSuccess
	case 1:
		// QA-V04: "help -h" asks for help about help; show the top-level help.
		if isHelpFlag(topics[0]) {
			writeTopHelp(stdout, cmds)
			return ExitSuccess
		}
		cmd := find(cmds, topics[0])
		if cmd == nil {
			return usageError(stderr, cmds, nil, "unknown command "+quote(topics[0]))
		}
		writeCommandHelp(stdout, cmd)
		return ExitSuccess
	default:
		return usageError(stderr, cmds, nil, "unexpected argument "+quote(topics[1]))
	}
}

// usageError prints a one-line error and the relevant usage on stderr and
// returns ExitUsage (ADR-0008: invalid invocation).
func usageError(stderr io.Writer, cmds []command, cmd *command, msg string) int {
	prefix := "repops"
	if cmd != nil {
		prefix += " " + cmd.name
	}
	fmt.Fprintf(stderr, "%s: %s\n\n", prefix, msg)
	if cmd != nil {
		writeCommandHelp(stderr, cmd)
	} else {
		writeTopHelp(stderr, cmds)
	}
	return ExitUsage
}

func writeTopHelp(w io.Writer, cmds []command) {
	var b strings.Builder
	b.WriteString("RepOps manages your GitHub repositories from the command line.\n\n")
	b.WriteString("Usage:\n  repops <command>\n\nCommands:\n")
	// The name column is as wide as the longest command name (UC-04 plan §3.1).
	width := len("help")
	for _, c := range cmds {
		width = max(width, len(c.name))
	}
	for _, c := range cmds {
		fmt.Fprintf(&b, "  %-*s %s\n", width, c.name, c.summary)
	}
	fmt.Fprintf(&b, "  %-*s %s\n", width, "help", "Show help for a command")
	b.WriteString("\nRun \"repops help <command>\" for details.\n")
	io.WriteString(w, b.String())
}

func writeCommandHelp(w io.Writer, cmd *command) {
	fmt.Fprintf(w, "Usage:\n  repops %s\n\n%s", cmd.name, cmd.help)
}

func find(cmds []command, name string) *command {
	for i := range cmds {
		if cmds[i].name == name {
			return &cmds[i]
		}
	}
	return nil
}

func isHelpFlag(s string) bool {
	return s == "-h" || s == "-help" || s == "--help"
}

// quote renders user-typed text as a Go-quoted string, so control characters
// are shown escaped instead of acting on the terminal.
func quote(s string) string { return strconv.Quote(s) }

// escape replaces non-printable runes in s with Go escape sequences. Used for
// messages that embed user input but are not quoted (flag package errors).
func escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			continue
		}
		q := strconv.QuoteRune(r)
		b.WriteString(q[1 : len(q)-1])
	}
	return b.String()
}
