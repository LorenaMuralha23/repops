package cli

import (
	"bufio"
	"io"
	"math/rand/v2"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// assignToOuterJob puts this process into an ordinary job that forbids nothing
// special and kills nothing: what a CI runner or a terminal may have made. The
// handle stays open for the life of the process.
func assignToOuterJob() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	// No breakaway flag: the process and its children cannot leave the job.
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	info.BasicLimitInformation.ActiveProcessLimit = 1000
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess())
}

// standin is the folder with the stand-in git (a copy of this test binary named
// git.exe) and the temporary location the stand-in parent uses.
type standin struct {
	dir, image, tmp string
}

func newStandin(t *testing.T) standin {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := standin{dir: t.TempDir(), tmp: t.TempDir()}
	s.image = filepath.Join(s.dir, procjobStandinName)
	if err := os.Link(exe, s.image); err == nil { // free; a copy is scanned again by the system on every start
		t.Cleanup(func() { killStandins(s.image) })
		return s
	}
	src, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(s.image, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { killStandins(s.image) })
	return s
}

// startParent starts the stand-in parent with spec, the stand-in git first on
// PATH and its own temporary location, and returns it with a channel of the
// lines it prints.
func (s standin) startParent(t *testing.T, spec string) (*osexec.Cmd, <-chan string) {
	t.Helper()
	cmd := selfCommand(t, procjobTestName, s.tmp, procjobParentEnv+"="+spec,
		"PATH="+s.dir+string(os.PathListSeparator)+os.Getenv("PATH"), "TMP="+s.tmp, "TEMP="+s.tmp)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return cmd, lines
}

// waitLine waits for the line "loop" and returns what came before it.
func waitLoop(t *testing.T, lines <-chan string) []string {
	t.Helper()
	var before []string
	deadline := time.After(20 * time.Second)
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				t.Fatalf("the stand-in parent ended before its loop: %q", before)
			}
			if l == "loop" {
				return before
			}
			before = append(before, l)
		case <-deadline:
			t.Fatalf("the stand-in parent never reached its loop: %q", before)
		}
	}
}

// killRounds starts the stand-in parent n times, kills each at a random moment
// in its loop (0 to 60 ms after it began) and returns the stand-in processes
// that are still alive afterwards. stopAt > 0 ends the rounds as soon as that
// many exist (the control). It returns how many rounds ran and how many parents
// reported "joined ok".
func killRounds(t *testing.T, s standin, spec string, n, stopAt int) (rounds, joined int, alive []uint32) {
	t.Helper()
	for rounds = 0; rounds < n; {
		cmd, lines := s.startParent(t, spec)
		before := waitLoop(t, lines)
		for _, l := range before {
			if l == "joined ok" {
				joined++
			} else if strings.HasPrefix(l, "joined ") {
				t.Fatalf("the parent could not join the job: %s", l)
			}
		}
		time.Sleep(time.Duration(rand.IntN(60_000)) * time.Microsecond)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		rounds++
		if stopAt > 0 && rounds%20 == 0 && len(settledStandins(s.image, 300*time.Millisecond)) >= stopAt {
			break
		}
	}
	return rounds, joined, settledStandins(s.image, 3*time.Second)
}

// settledStandins returns the processes of the stand-in image that are still alive
// after waiting up to d for them to end (killing a job is asynchronous).
func settledStandins(image string, d time.Duration) []uint32 {
	deadline := time.Now().Add(d)
	for {
		alive := standinPIDs(image)
		if len(alive) == 0 || time.Now().After(deadline) {
			return alive
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// standinPIDs lists the live processes whose image is exactly image.
func standinPIDs(image string) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []uint32
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if !strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), procjobStandinName) {
			continue
		}
		h, oerr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if oerr != nil {
			continue
		}
		var code uint32
		var buf [windows.MAX_LONG_PATH]uint16
		n := uint32(len(buf))
		if windows.GetExitCodeProcess(h, &code) == nil && code == 259 /* STILL_ACTIVE */ &&
			windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil &&
			strings.EqualFold(windows.UTF16ToString(buf[:n]), image) {
			out = append(out, pe.ProcessID)
		}
		_ = windows.CloseHandle(h)
	}
	return out
}

// killStandins ends every process of the stand-in image (cleanup).
func killStandins(image string) {
	for _, pid := range standinPIDs(image) {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			_ = windows.TerminateProcess(h, 1)
			_ = windows.CloseHandle(h)
		}
	}
}

// D-069 (1), QA-S7-1: with the mitigation, a parent killed at random moments
// while it starts git again and again leaves no git behind. Each round kills the
// stand-in parent while the real copier runs "git --version" (a stand-in git)
// through startTree: suspended start, job assignment, resume. The control below
// shows that the same rounds do leave orphans without the mitigation.
func TestKillChildrenOnExitLeavesNoOrphanWhenTheParentIsKilled(t *testing.T) {
	s := newStandin(t)
	const kills = 200
	rounds, joined, alive := killRounds(t, s, "join", kills, 0)
	t.Logf("kills %d, parents that joined the job %d, stand-in git processes left %d", rounds, joined, len(alive))
	if rounds < kills || joined != rounds {
		t.Fatalf("%d kills, %d joined", rounds, joined)
	}
	if len(alive) != 0 {
		t.Fatalf("%d stand-in git processes survived %d kills of a parent that joined the job: %v", len(alive), rounds, alive)
	}
}

// The control of the test above: the same rounds without the mitigation leave a
// suspended git behind now and then (QA measured 10 in 260 random kills). It
// stops at the first orphan found after a batch of 20 kills, or fails at 600, so
// a green run of the test above is not a window that was never hit.
func TestWithoutKillChildrenOnExitARandomKillLeavesOrphans(t *testing.T) {
	s := newStandin(t)
	rounds, _, alive := killRounds(t, s, "nojoin", 600, 1)
	t.Logf("kills %d, stand-in git processes left without the mitigation: %d", rounds, len(alive))
	if len(alive) == 0 {
		t.Fatalf("no orphan in %d kills: the control does not show the window, so the test above proves nothing", rounds)
	}
}

// The job nests: inside an ordinary outer job (what a CI runner or a terminal can
// make), the process still joins its own job, and the copier's per-process jobs
// still nest under it, so every git check succeeds and the parent ends normally.
func TestKillChildrenOnExitNestsInsideAnOuterJob(t *testing.T) {
	s := newStandin(t)
	cmd, lines := s.startParent(t, "join,outer,count=15")
	before := waitLoop(t, lines)
	if len(before) != 1 || before[0] != "joined ok" {
		t.Fatalf("before the loop: %q", before)
	}
	var rest []string
	for l := range lines {
		rest = append(rest, l)
	}
	if err := cmd.Wait(); err != nil || len(rest) != 1 || rest[0] != "done 15" {
		t.Fatalf("parent: err %v, output %q", err, rest)
	}
	if left := settledStandins(s.image, 2*time.Second); len(left) != 0 {
		t.Fatalf("%d stand-in git processes left", len(left))
	}
}

// A normal end of the process also ends what is still in the job: a stand-in
// parent that finishes leaves nothing (the job closes with the process).
func TestKillChildrenOnExitIsHarmlessForANormalRun(t *testing.T) {
	s := newStandin(t)
	cmd, lines := s.startParent(t, "join,count=5")
	waitLoop(t, lines)
	for range lines {
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("parent: %v", err)
	}
}
