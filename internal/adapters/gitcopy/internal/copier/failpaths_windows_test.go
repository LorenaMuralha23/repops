//go:build windows

package copier_test

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// Step zero Z-1e (QA-P5-5): a failure after Start (the assignment to the job
// or the resume of the thread) terminates the process: git never runs, no
// request reaches the server, nothing is left suspended, no isolation folder
// remains, and the result is a launch failure (unclassified by the caller).
func TestFailurePathsAfterStartTerminateTheProcess(t *testing.T) {
	for _, stage := range []string{"assign", "resume"} {
		t.Run(stage, func(t *testing.T) {
			var mu sync.Mutex
			var pids []int
			e := newEnv(t, func(p int) { mu.Lock(); pids = append(pids, p); mu.Unlock() }, 0, nil)
			var iso []string
			e.c.Observe(func(o copier.Observed) { iso = append(iso, o.IsoDir) })
			mu.Lock()
			pids = nil
			mu.Unlock()
			e.c.SetForceFail(stage)
			defer e.c.SetForceFail("")

			out := e.run(context.Background(), "ls-remote", "--", e.repoURL("alpha"))
			if out.LaunchErr == nil || out.Started {
				t.Fatalf("outcome = %+v, want a launch failure", out)
			}
			if n := len(e.srv.Requests()); n != 0 {
				t.Fatalf("git ran: %d requests reached the server", n)
			}
			for _, d := range iso {
				if _, err := os.Stat(d); err == nil {
					t.Errorf("isolation folder %s remains", d)
				}
			}
			if len(iso) != 1 {
				t.Errorf("observed %d runs", len(iso))
			}
			mu.Lock()
			defer mu.Unlock()
			for _, p := range pids {
				if running(p) {
					t.Errorf("process %d is still running", p)
				}
			}
			// After a "resume" failure OnStart was called (the process was in the job); after "assign" it never was.
			if stage == "assign" && len(pids) != 0 {
				t.Errorf("OnStart called before the assignment: %v", pids)
			}
			if stage == "resume" && len(pids) != 1 {
				t.Errorf("OnStart calls = %v, want 1", pids)
			}
		})
	}
}
