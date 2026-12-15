package copier

import (
	"bytes"
	"testing"
)

// The capture buffers are bounded: standard error keeps its last bytes without
// growing past twice the cap, standard output keeps its first bytes and flags
// the excess, so a runaway git cannot exhaust memory.
func TestTailWriterIsBoundedAndKeepsTheEnd(t *testing.T) {
	w := &tailWriter{max: 100}
	for i := 0; i < 1000; i++ {
		_, _ = w.Write(bytes.Repeat([]byte{byte('a' + i%26)}, 37))
		if len(w.buf) > 2*w.max+37 {
			t.Fatalf("buffer grew to %d", len(w.buf))
		}
	}
	_, _ = w.Write([]byte("END"))
	got := w.bytes()
	if len(got) != 100 || !bytes.HasSuffix(got, []byte("END")) {
		t.Fatalf("len %d tail %q", len(got), got[len(got)-5:])
	}
	short := &tailWriter{max: 100}
	_, _ = short.Write([]byte("abc"))
	if string(short.bytes()) != "abc" {
		t.Fatalf("short = %q", short.bytes())
	}
}

func TestCapWriterKeepsTheStartAndFlagsTheExcess(t *testing.T) {
	w := &capWriter{max: 10}
	n, err := w.Write([]byte("0123456"))
	if n != 7 || err != nil || w.over {
		t.Fatalf("n %d err %v over %v", n, err, w.over)
	}
	if n, _ := w.Write([]byte("789")); n != 3 || w.over || string(w.buf) != "0123456789" {
		t.Fatalf("exactly at the cap: buf %q over %v", w.buf, w.over)
	}
	if n, _ := w.Write([]byte("X")); n != 1 || !w.over || string(w.buf) != "0123456789" {
		t.Fatalf("one over the cap: buf %q over %v", w.buf, w.over)
	}
	w2 := &capWriter{max: 5}
	_, _ = w2.Write([]byte("abcdefgh"))
	if string(w2.buf) != "abcde" || !w2.over {
		t.Fatalf("straddling: buf %q over %v", w2.buf, w2.over)
	}
}

// Plan §5.4, D-5: the limits and the class of a timeout of RepOps' own.
func TestCommandLimitsAndTimeoutClasses(t *testing.T) {
	for _, tc := range []struct {
		cmd     gitCommand
		timeout string
		class   failClass
	}{
		{cmdVersion, "30s", classUnclassified},
		{cmdLsRemote, "2m0s", classNetwork},
		{cmdForEachRef, "1m0s", classUnclassified},
		{cmdClone, "0s", classUnclassified}, // no total limit on a clone
	} {
		if got := tc.cmd.timeout().String(); got != tc.timeout {
			t.Errorf("command %d: timeout %s, want %s", tc.cmd, got, tc.timeout)
		}
		if got := tc.cmd.timeoutClass(); got != tc.class {
			t.Errorf("command %d: class %d, want %d", tc.cmd, got, tc.class)
		}
	}
	if refListCap != 64<<20 || stderrCap != 1<<20 || smallStdoutCap != 1<<20 {
		t.Errorf("caps: %d %d %d", refListCap, stderrCap, smallStdoutCap)
	}
	if New(Production()).versionTimeout.String() != "30s" {
		t.Error("the version check timeout is not 30 s")
	}
}
