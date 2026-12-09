//go:build windows

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

var (
	logf      *os.File
	zeroReads int
	conin     syscall.Handle
)

func logln(format string, a ...any) {
	fmt.Fprintf(logf, format+"\n", a...)
	_ = logf.Sync()
}

type readRes struct {
	b   byte
	n   int
	err error
}

// readOne does a one-byte os.Stdin read in a goroutine so a blocked read can be
// reported instead of hanging the spike. A timed-out read stays pending.
func readOne(timeout time.Duration) (readRes, bool) {
	ch := make(chan readRes, 1)
	go func() {
		var buf [1]byte
		n, err := os.Stdin.Read(buf[:])
		if n == 0 && err == nil {
			zeroReads++
		}
		ch <- readRes{buf[0], n, err}
	}()
	select {
	case r := <-ch:
		return r, true
	case <-time.After(timeout):
		return readRes{}, false
	}
}

// readLine1 reads one byte at a time up to and including '\n'.
func readLine1(timeout time.Duration) (string, error) {
	var out []byte
	for {
		r, ok := readOne(timeout)
		if !ok {
			return fmt.Sprintf("%q", out), fmt.Errorf("timeout (read still pending)")
		}
		if r.n > 0 {
			out = append(out, r.b)
			if r.b == '\n' {
				return fmt.Sprintf("%q", out), nil
			}
		}
		if r.err != nil {
			return fmt.Sprintf("%q", out), r.err
		}
	}
}

func events() uint32 {
	n, err := pendingEvents(conin)
	if err != nil {
		logln("  GetNumberOfConsoleInputEvents error: %v", err)
	}
	return n
}

func runChild(name, outPath string) {
	var err error
	logf, err = os.Create(outPath)
	if err != nil {
		os.Exit(2)
	}
	defer logf.Close()
	go func() { // watchdog
		time.Sleep(30 * time.Second)
		logln("WATCHDOG: scenario exceeded 30s, exiting")
		os.Exit(3)
	}()
	conin, err = openConin()
	if err != nil {
		logln("openConin: %v", err)
		return
	}
	if len(os.Args) > 4 && os.Args[4] == "enablectrlc" {
		enableCtrlC()
		logln("Ctrl+C handling explicitly re-enabled (SetConsoleCtrlHandler(NULL, FALSE))")
	}
	mode, _ := consoleMode(conin)
	logln("windows=%s %s", windowsVersion(), hostInfo())
	logln("console processes=%d input mode=0x%X (LINE=0x2 ECHO=0x4 PROCESSED=0x1)", consoleProcessCount(), mode)
	switch name {
	case "q1":
		q1()
	case "q2a", "q2b", "q2c":
		q2(name)
	case "q3":
		q3()
	case "q4a", "q4b":
		q4(name)
	case "q5a", "q5b":
		q5(name)
	case "q6":
		q6()
	}
	logln("(0, nil) reads observed in this scenario: %d", zeroReads)
}

func q1() {
	must(inject(conin, "public\r3\r"))
	logln("Q1 injected %q as one block; input events queued=%d", "public\r3\r", events())
	l1, err := readLine1(3 * time.Second)
	logln("Q1 one-byte reads, first line=%s err=%v; events left in queue=%d", l1, err, events())
	must(flushInput(conin))
	logln("Q1 after FlushConsoleInputBuffer events left=%d", events())
	must(inject(conin, "x\r"))
	l2, err := readLine1(3 * time.Second)
	logln("Q1 next line after flush+inject(\"x\\r\")=%s err=%v (expected \"x\\r\\n\", not the discarded \"3\")", l2, err)

	// Control: the same block without the flush.
	must(flushInput(conin))
	must(inject(conin, "public\r3\r"))
	a, _ := readLine1(3 * time.Second)
	b, err := readLine1(3 * time.Second)
	logln("Q1 control without flush: first=%s second=%s err=%v", a, b, err)
}

func q2(name string) {
	switch name {
	case "q2a":
		must(inject(conin, "\x1a\r"))
		logln("Q2a injected Ctrl+Z, Enter")
	case "q2b":
		must(inject(conin, "ab\x1a\r"))
		logln("Q2b injected a, b, Ctrl+Z, Enter (Ctrl+Z mid-line)")
	case "q2c":
		must(inject(conin, "\x1a"))
		logln("Q2c injected Ctrl+Z only (no Enter)")
	}
	for i := 1; i <= 6; i++ {
		r, ok := readOne(2 * time.Second)
		if !ok {
			logln("  read %d: no return within 2s (blocked)", i)
			break
		}
		logln("  read %d: n=%d byte=%#x err=%v", i, r.n, r.b, r.err)
	}
	if name == "q2c" {
		must(inject(conin, "\r"))
		logln("Q2c injected Enter after the blocked read")
		time.Sleep(time.Second)
	}
}

// q3 feeds varied input through one-byte reads and counts (0, nil) results.
func q3() {
	inputs := []string{"\r", "ab\r", "\x1a\r", "ab\x1a\r", "\r", "x\r"}
	reads := 0
	for _, in := range inputs {
		must(inject(conin, in))
		for {
			r, ok := readOne(1500 * time.Millisecond)
			reads++
			logln("  input %q read: ok=%v n=%d byte=%#x err=%v", in, ok, r.n, r.b, r.err)
			if !ok {
				logln("  input %q: blocked after drain", in)
				break
			}
			if r.err != nil {
				logln("  input %q: err=%v", in, r.err)
				break
			}
			if r.b == '\n' {
				break
			}
		}
		if events() == 0 {
			// done with this input; leftover pending goroutine only if blocked
		}
	}
	logln("Q3 total one-byte reads=%d; (0, nil) results counted=%d", reads, zeroReads)
}

func q4(name string) {
	pending := make(chan readRes, 1)
	go func() {
		var buf [1]byte
		n, err := os.Stdin.Read(buf[:])
		pending <- readRes{buf[0], n, err}
	}()
	time.Sleep(500 * time.Millisecond)
	if name == "q4b" {
		must(inject(conin, "ab"))
		logln("Q4b injected partial line \"ab\" (no Enter) while the read is pending; queued events=%d", events())
		time.Sleep(300 * time.Millisecond)
	}
	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- flushInput(conin) }()
	select {
	case e := <-done:
		logln("Q4 FlushConsoleInputBuffer with a pending read returned after %v err=%v", time.Since(start), e)
	case <-time.After(3 * time.Second):
		logln("Q4 FlushConsoleInputBuffer BLOCKED for more than 3s with a pending read")
		return
	}
	select {
	case r := <-pending:
		logln("Q4 pending read returned right after the flush: n=%d byte=%#x err=%v", r.n, r.b, r.err)
	case <-time.After(700 * time.Millisecond):
		logln("Q4 pending read still pending 700ms after the flush")
	}
	must(inject(conin, "z\r"))
	logln("Q4 injected %q after the flush", "z\r")
	select {
	case r := <-pending:
		logln("Q4 pending read returned: n=%d byte=%q err=%v", r.n, r.b, r.err)
	case <-time.After(2 * time.Second):
		logln("Q4 pending read did not return within 2s after injecting a line")
	}
	rest, err := readLine1(1500 * time.Millisecond)
	logln("Q4 next line read afterwards=%s err=%v", rest, err)
}

func q5(name string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	pending := make(chan readRes, 1)
	go func() {
		var buf [1]byte
		n, err := os.Stdin.Read(buf[:])
		pending <- readRes{buf[0], n, err}
	}()
	time.Sleep(700 * time.Millisecond)
	if name == "q5a" {
		logln("Q5a GenerateConsoleCtrlEvent(CTRL_C_EVENT) with a pending cooked read: err=%v", ctrlC())
	} else {
		must(inject(conin, "\x03"))
		logln("Q5b injected a Ctrl+C key event (VK C, char 0x03, left Ctrl) with a pending cooked read")
	}
	select {
	case <-ctx.Done():
		logln("Q5 signal context fired: yes (%v)", ctx.Err())
	case <-time.After(3 * time.Second):
		logln("Q5 signal context fired: NO within 3s")
	}
	select {
	case r := <-pending:
		logln("Q5 pending read returned: n=%d byte=%#x err=%v", r.n, r.b, r.err)
	case <-time.After(1500 * time.Millisecond):
		logln("Q5 pending read is still blocked 1.5s after Ctrl+C")
		must(inject(conin, "k\r"))
		select {
		case r := <-pending:
			logln("Q5 after injecting a line the read returned: n=%d byte=%q err=%v", r.n, r.b, r.err)
		case <-time.After(2 * time.Second):
			logln("Q5 still blocked after injecting a line")
		}
	}
}

func q6() {
	must(inject(conin, "public\r3\r"))
	br := bufio.NewReader(os.Stdin)
	type res struct {
		s   string
		err error
	}
	ch := make(chan res, 1)
	go func() { s, err := br.ReadString('\n'); ch <- res{s, err} }()
	select {
	case r := <-ch:
		logln("Q6 bufio first ReadString=%q err=%v; bytes buffered inside bufio=%d; console events left=%d", r.s, r.err, br.Buffered(), events())
		s2 := make(chan res, 1)
		go func() { s, err := br.ReadString('\n'); s2 <- res{s, err} }()
		select {
		case r2 := <-s2:
			logln("Q6 bufio second ReadString (no flush)=%q err=%v", r2.s, r2.err)
		case <-time.After(2 * time.Second):
			logln("Q6 bufio second ReadString blocked")
		}
	case <-time.After(3 * time.Second):
		logln("Q6 bufio first ReadString blocked")
	}
	// Second block, flush after the first line.
	must(flushInput(conin))
	must(inject(conin, "public\r3\r"))
	br2 := bufio.NewReader(os.Stdin)
	s, err := br2.ReadString('\n')
	must(flushInput(conin))
	logln("Q6 bufio with flush: first=%q err=%v buffered=%d events after flush=%d", s, err, br2.Buffered(), events())
	_ = io.EOF
}

func must(err error) {
	if err != nil {
		logln("FATAL: %v", err)
		os.Exit(4)
	}
}
