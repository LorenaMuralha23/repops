package cli

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/term"
)

// AC-18 (unit part), plan §6.1: the production predicates are false for a
// pipe and for the null device, so the S-9 check refuses them; the check
// needs both input and output.
func TestTerminalPredicatesRefuseNonTerminals(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pr.Close()
	defer pw.Close()
	nulIn, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer nulIn.Close()
	nulOut, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer nulOut.Close()
	for name, vt := range map[string]Terminal{
		"pipe":        fileTerminal(pr, pw),
		"null device": fileTerminal(nulIn, nulOut),
	} {
		t.Run(name, func(t *testing.T) {
			if vt.InIsTerminal() || vt.OutIsTerminal() || vt.interactive() {
				t.Fatalf("in %v, out %v, interactive %v; want all false",
					vt.InIsTerminal(), vt.OutIsTerminal(), vt.interactive())
			}
			vt.DiscardInput() // best effort: harmless on a non-terminal
		})
	}
}

func TestTerminalInteractiveNeedsBoth(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	for _, c := range []struct {
		in, out func() bool
		want    bool
	}{{yes, yes, true}, {yes, no, false}, {no, yes, false}, {no, no, false}} {
		if got := (Terminal{InIsTerminal: c.in, OutIsTerminal: c.out}).interactive(); got != c.want {
			t.Errorf("in %v, out %v: interactive %v, want %v", c.in(), c.out(), got, c.want)
		}
	}
}

// QA-P3-23, QA-P3-25, AC-24 clause: the input OSTerminal produces is
// os.Stdin itself, and the value the runner passes to tea.WithInput for it
// (programInput, decided on the value) is os.Stdin itself when it is a
// terminal: no wrapper, so the library sets raw mode and uses its console
// reader. Under "go test" os.Stdin is usually not a terminal, so the
// terminal case is driven by a descriptor predicate that reports os.Stdin's
// descriptor as a terminal; the real predicate is checked when stdin is one.
func TestProductionInputIsStdinItself(t *testing.T) {
	vt := OSTerminal()
	if f, ok := vt.In.(*os.File); !ok || f != os.Stdin {
		t.Fatalf("OSTerminal().In is %T, want os.Stdin itself", vt.In)
	}
	if f, ok := vt.Out.(*os.File); !ok || f != os.Stdout {
		t.Fatalf("OSTerminal().Out is %T, want os.Stdout itself", vt.Out)
	}
	stdinIsConsole := func(fd uintptr) bool { return fd == os.Stdin.Fd() }
	if got := programInput(vt.In, stdinIsConsole); got != io.Reader(os.Stdin) {
		t.Fatalf("programInput(os.Stdin) on a terminal = %T, want os.Stdin itself", got)
	}
	if term.IsTerminal(os.Stdin.Fd()) {
		if got := programInput(vt.In, term.IsTerminal); got != io.Reader(os.Stdin) {
			t.Fatalf("programInput(os.Stdin, term.IsTerminal) = %T, want os.Stdin itself", got)
		}
	} else {
		t.Log("os.Stdin is not a terminal in this run: the real-predicate case is not exercised")
		if got := programInput(vt.In, term.IsTerminal); got == io.Reader(os.Stdin) {
			t.Fatal("a non-terminal os.Stdin was passed unwrapped: input EOF would leave the view open")
		}
	}
}

// Plan §6.2 step 4: only non-terminal input is wrapped, decided on the
// value: a reader that is not a file is wrapped whatever the predicate says;
// a file is wrapped only when its descriptor is not a terminal.
func TestProgramInputWrapsOnlyNonTerminals(t *testing.T) {
	always := func(uintptr) bool { return true }
	never := func(uintptr) bool { return false }
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	if _, ok := programInput(pr, always).(eofIsError); !ok {
		t.Fatal("a reader that is not a file was not wrapped")
	}
	fr, fw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer fr.Close()
	defer fw.Close()
	if _, ok := programInput(fr, never).(eofIsError); !ok {
		t.Fatal("a non-terminal file was not wrapped")
	}
	if _, ok := programInput(fr, term.IsTerminal).(eofIsError); !ok {
		t.Fatal("a pipe file was not wrapped with the real predicate")
	}
	if got := programInput(fr, always); got != io.Reader(fr) {
		t.Fatalf("a terminal file was wrapped: %T", got)
	}
}

func TestEOFIsError(t *testing.T) {
	r := eofIsError{r: strings.NewReader("ab")}
	buf := make([]byte, 4)
	if n, err := r.Read(buf); n != 2 || err != nil {
		t.Fatalf("first read: %d, %v", n, err)
	}
	if _, err := r.Read(buf); !errors.Is(err, errInputClosed) || errors.Is(err, io.EOF) {
		t.Fatalf("read at EOF: %v, want errInputClosed and not io.EOF", err)
	}
	other := errors.New("other")
	if _, err := (eofIsError{r: errReader{other}}).Read(buf); err != other {
		t.Fatalf("other errors pass through: %v", err)
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
