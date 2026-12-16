package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
)

// UC-05 D-069 (1), QA-S7-1: the mitigation of the suspended-git orphan window
// (KillChildrenOnExit) and its evidence. The pieces here run on every OS; the
// Windows-only parts are in procjob_windows_test.go.
//
// The test binary plays two roles besides the tests, both gated in TestMain
// (selectharness_test.go) before m.Run, so nothing here reaches the shipped
// binary:
//
//   - the stand-in git: a copy of this binary named git.exe, which answers
//     "git --version" and ends at once (the environment of a git started by the
//     copier is an allowlist, so the role is recognized by the executable's
//     name, not by a variable);
//   - the stand-in parent: the process the tests kill. It starts the real copier's
//     git check in a loop, so the real startTree (suspended start, job
//     assignment, resume) runs again and again, and a kill lands in its window
//     now and then.

// Environment variables of the test binary only (never read by repops).
const (
	procjobParentEnv = "REPOPS_PROCJOB_PARENT" // "join" or "nojoin", optionally with ",outer" and ",count=N"
	// procjobStandinName is the name of the stand-in git (the copier accepts
	// only an executable with the extension .exe on Windows).
	procjobStandinName = "git.exe"
)

// procjobTestName is the -test.run value a parent passes to the stand-in
// parent. A placeholder when reached through m.Run: the gate runs first.
const procjobTestName = "TestProcjobParent"

func TestProcjobParent(t *testing.T) {
	t.Skip("child-process entry point: runs only from TestMain with " + procjobParentEnv + " set")
}

// isStandinGit reports whether this process was started as the stand-in git.
func isStandinGit() bool {
	return len(os.Args) > 0 && strings.EqualFold(filepath.Base(os.Args[0]), procjobStandinName)
}

// runStandinGit answers like git for the one command the copier's git check runs.
func runStandinGit() int {
	for _, a := range os.Args[1:] {
		if a == "--version" {
			fmt.Println("git version 2.54.0.windows.1")
			return 0
		}
	}
	fmt.Fprintln(os.Stderr, "standin git: unsupported command")
	return 1
}

// runProcjobParent is the stand-in parent. spec is "join" (calls
// KillChildrenOnExit, as main does) or "nojoin" (the control), optionally
// followed by ",outer" (first joins an ordinary outer job, as a CI runner or a
// terminal may have made, so the self job must nest) and ",count=N" (N git
// checks, then exit 0 instead of looping until killed). It prints "ready" lines
// that the test reads: "joined <error or ok>" and then "loop".
func runProcjobParent(spec string) int {
	var join, outer bool
	count := 0
	for i, part := range strings.Split(spec, ",") {
		switch {
		case i == 0 && part == "join":
			join = true
		case i == 0 && part == "nojoin":
		case part == "outer":
			outer = true
		case strings.HasPrefix(part, "count="):
			if _, err := fmt.Sscanf(part, "count=%d", &count); err != nil {
				fmt.Println("bad spec", spec)
				return 2
			}
		default:
			fmt.Println("bad spec", spec)
			return 2
		}
	}
	if outer {
		if err := assignToOuterJob(); err != nil {
			fmt.Println("outer job:", err)
			return 2
		}
	}
	if join {
		if err := KillChildrenOnExit(); err != nil {
			fmt.Println("joined", err)
		} else {
			fmt.Println("joined ok")
		}
	}
	fmt.Println("loop")
	for i := 0; count == 0 || i < count; i++ {
		// A new copier each time: the version check is cached per copier.
		if err := gitcopy.New().CheckGit(context.Background()); err != nil {
			fmt.Println("check failed:", err)
			return 1
		}
	}
	fmt.Println("done", count)
	return 0
}
