package main

import (
	"bytes"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
)

const nRepos = 200 // NFR-09 asks for >= 150; PoC-1 scope says 200.

var (
	keySpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyUp    = tea.KeyPressMsg{Code: tea.KeyUp}
	keyBack  = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keyCtrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	keyCtrlA = tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	keyCtrlU = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
)

func start(t *testing.T, m tea.Model, w, h int) *teatest.TestModel {
	t.Helper()
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h))
	t.Cleanup(func() { _ = tm.Quit() })
	return tm
}

// probe returns the model state after every previously sent message has been
// processed.
func probe(t *testing.T, tm *teatest.TestModel) snapshot {
	t.Helper()
	ch := make(chan snapshot, 1)
	tm.Send(probeMsg{reply: ch})
	select {
	case s := <-ch:
		return s
	case <-time.After(3 * time.Second):
		t.Fatal("probe timed out")
		return snapshot{}
	}
}

// eventually re-probes until cond holds. Needed for huh, whose dynamic
// description is computed by an asynchronous command.
func eventually(t *testing.T, tm *teatest.TestModel, what string, cond func(snapshot) bool) snapshot {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s := probe(t, tm)
		if cond(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition never met: %s\n--- last view ---\n%s", what, s.View)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func send(tm *teatest.TestModel, msgs ...tea.Msg) {
	for _, m := range msgs {
		tm.Send(m)
	}
}

func finish(t *testing.T, tm *teatest.TestModel) (tea.Model, []byte) {
	t.Helper()
	fm := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second))
	out, err := io.ReadAll(tm.FinalOutput(t, teatest.WithFinalTimeout(5*time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	return fm, out
}

func contains(view, s string) bool { return strings.Contains(view, s) }

var sgrRE = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// plain removes SGR styling added by lipgloss so text split by styles matches.
func plain(view string) string { return sgrRE.ReplaceAllString(view, "") }

func requireIDs(t *testing.T, got []int, want ...int) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("selected IDs = %v, want %v", got, want)
	}
}

// listLines returns the rendered lines that are list entries for repo names
// starting with prefix (independent of the UI's checkbox glyphs).
func linesContaining(view, s string) int {
	n := 0
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, s) {
			n++
		}
	}
	return n
}

// hostileRaw are byte sequences from the fixtures that must never reach the
// terminal unescaped (NFR-08).
var hostileRaw = []string{
	"\x1b]0;PWNED",                                                 // OSC title
	"\x1b]8;;https://evil",                                         // OSC 8 hyperlink
	"\x1b[31;5m",                                                   // SGR from data
	"\xe2\x80\xae",                                                 // U+202E RLO
	"\xc2\x9b",                                                     // U+009B C1 CSI
	"\xe2\x80\x8b", "\xe2\x81\xa6", "\xe2\x81\xa9", "\xe2\x80\xa8", // U+200B, U+2066, U+2069, U+2028
	"evil-newline\n",
	"\roverwrite",
	"\a\a\a",
	"\xff\xfe",
}

func requireNoHostileBytes(t *testing.T, where string, b []byte) {
	t.Helper()
	for _, h := range hostileRaw {
		if bytes.Contains(b, []byte(h)) {
			t.Errorf("%s contains raw hostile sequence %q", where, h)
		}
	}
}
