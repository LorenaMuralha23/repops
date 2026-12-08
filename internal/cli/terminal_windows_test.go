package cli

import (
	"io"
	"os"
	"testing"
	"unsafe"

	"github.com/charmbracelet/x/term"
	"golang.org/x/sys/windows"
)

// openConsoleInput opens the console input buffer, or skips the test when
// the run has no console (e.g. output piped by a tool): not verified then.
func openConsoleInput(t *testing.T) *os.File {
	t.Helper()
	f, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no console attached (%v): not verified in this run", err)
	}
	if !term.IsTerminal(f.Fd()) {
		f.Close()
		t.Skip("CONIN$ is not a console: not verified in this run")
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// inputRecord is INPUT_RECORD with a KEY_EVENT_RECORD (20 bytes).
type inputRecord struct {
	eventType uint16
	_         uint16
	keyDown   int32
	repeat    uint16
	vk        uint16
	scan      uint16
	char      uint16
	ctrl      uint32
}

// S-11, plan §6.4 (Windows, best effort): key records waiting in the
// console input buffer are gone after the production discard. Needs a
// console; skipped (not verified) without one.
func TestDiscardInputFlushesConsole(t *testing.T) {
	f := openConsoleInput(t)
	h := windows.Handle(f.Fd())
	if unsafe.Sizeof(inputRecord{}) != 20 {
		t.Fatalf("INPUT_RECORD layout: %d bytes", unsafe.Sizeof(inputRecord{}))
	}
	recs := []inputRecord{
		{eventType: 1, keyDown: 1, repeat: 1, vk: 0x41, char: 'a'},
		{eventType: 1, keyDown: 0, repeat: 1, vk: 0x41, char: 'a'},
	}
	var written uint32
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("WriteConsoleInputW")
	if r, _, err := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&recs[0])), uintptr(len(recs)),
		uintptr(unsafe.Pointer(&written))); r == 0 {
		t.Skipf("WriteConsoleInputW failed (%v): not verified in this run", err)
	}
	var n uint32
	if err := windows.GetNumberOfConsoleInputEvents(h, &n); err != nil || n < uint32(len(recs)) {
		t.Fatalf("before the discard: %d events (err %v), want at least %d", n, err, len(recs))
	}
	discardInput(f)
	if err := windows.GetNumberOfConsoleInputEvents(h, &n); err != nil || n != 0 {
		t.Fatalf("after the discard: %d events (err %v), want 0", n, err)
	}
}

// QA-P3-23 with a real console handle: a console file is passed to the
// library as it is. Skipped (not verified) without a console.
func TestConsoleInputIsNotWrapped(t *testing.T) {
	f := openConsoleInput(t)
	if got := programInput(f, term.IsTerminal); got != io.Reader(f) {
		t.Fatalf("a console input was wrapped: %T", got)
	}
}
