package exec_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/exec"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/status"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
	"github.com/LorenaMuralha23/repops/internal/testfakes/execfake"
)

const gitSaid = "fatal: something"

// paths checks the two path fields of an entry.
func paths(t *testing.T, e exec.Entry, copied, incomplete string) {
	t.Helper()
	if e.CopyPath != copied || e.IncompleteFolder != incomplete {
		t.Errorf("repository %d: copy %q, incomplete %q; want %q, %q",
			e.Repo.ID, e.CopyPath, e.IncompleteFolder, copied, incomplete)
	}
}

// copied checks the copier steps recorded for one repository.
func (h *harness) copied(id int64, copies, refChecks int) {
	h.t.Helper()
	got := [2]int{h.copier.Count(execfake.MethodCopy, id), h.copier.Count(execfake.MethodCheckReferences, id)}
	if got != [2]int{copies, refChecks} {
		h.t.Errorf("repository %d: copies, reference checks = %v, want %v", id, got, [2]int{copies, refChecks})
	}
}

// failedCopy is a copy that ends with the given status and leaves its
// temporary folder behind.
func failedCopy(id int64, s ports.CopyStatus) execfake.CopyReply {
	return execfake.CopyReply{Announce: tempFolder(id),
		Result: ports.CopyResult{Status: s, Text: safe(gitSaid), TempFolder: tempFolder(id)}}
}

// UC-06 AC-26, BR-10, BR-17, S-16: the exact order of a deletion with copy.
func TestCopyGateOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, withCopy, 2)
		report := h.run(context.Background())

		var wantLog []string
		for _, n := range []string{"1", "2"} {
			wantLog = append(wantLog, "starting "+n+" of 2: Owner/repo-"+n, "Read "+n, "Copy "+n,
				"CheckReferences "+n, "Read "+n, "in flight true", "Change "+n, "in flight false", "recorded "+n)
		}
		if !slices.Equal(h.log, wantLog) {
			t.Errorf("log:\n%s\nwant:\n%s", strings.Join(h.log, "\n"), strings.Join(wantLog, "\n"))
		}
		for i, e := range report.Entries {
			check(t, e, succeeded)
			paths(t, e, copyPath(int64(i+1)), "")
		}
		for _, s := range h.copier.Steps {
			wantPath := destination
			if s.Method == execfake.MethodCheckReferences {
				wantPath = copyPath(s.Repo.ID) // the path the copy returned
			}
			if s.Path != wantPath || s.Repo != repo(s.Repo.ID) || s.Access.Reveal() != accessToken {
				t.Errorf("%s %d: path %q, or snapshot or token differ", s.Method, s.Repo.ID, s.Path)
			}
		}
		h.probes(0)
		if report.Class() != status.ClassSuccess {
			t.Errorf("class = %v", report.Class())
		}
	})
}

// UC-06 AC-26, ADR-0005 item 6: the spacing is waited after the copy and before
// the final reads, and nothing separates the last read from the delete.
func TestCopyGateSpacing(t *testing.T) {
	const readTime = 100 * time.Millisecond
	for _, tc := range []struct {
		name     string
		copyTime time.Duration
		// from the return of delete 1 to the start of reference check 2
		want time.Duration
	}{
		{"short copy", 200 * time.Millisecond, time.Second},
		{"copy longer than the spacing", 5 * time.Second, 5*time.Second + readTime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, withCopy, 2)
				readDone, changeStart := map[int64]time.Time{}, map[int64]time.Time{}
				changeDone, refStart := map[int64]time.Time{}, map[int64]time.Time{}
				h.during = func(_ context.Context, method string, id int64) {
					switch method {
					case execfake.MethodRead:
						time.Sleep(readTime)
						readDone[id] = time.Now() // the last one is the final read
					case execfake.MethodCopy:
						time.Sleep(tc.copyTime)
					case execfake.MethodCheckReferences:
						refStart[id] = time.Now()
					case execfake.MethodChange:
						changeStart[id] = time.Now()
						time.Sleep(time.Second / 2)
						changeDone[id] = time.Now()
					}
				}
				h.run(context.Background())

				for id := int64(1); id <= 2; id++ {
					if gap := changeStart[id].Sub(readDone[id]); gap != 0 {
						t.Errorf("repository %d: %v between the final read and the delete", id, gap)
					}
				}
				i := slices.IndexFunc(h.fake.Steps, func(s execfake.Step) bool { return s.Repo.ID == 2 })
				if gap := h.fake.Steps[i].At.Sub(changeDone[1]); gap != 0 {
					t.Errorf("the first read of repository 2 waited %v", gap)
				}
				if gap := refStart[2].Sub(changeDone[1]); gap != tc.want {
					t.Errorf("reference check 2 started %v after delete 1, want %v", gap, tc.want)
				}
				if gap := changeStart[2].Sub(changeDone[1]); gap < time.Second {
					t.Errorf("deletes %v apart, want at least 1s", gap)
				}
			})
		})
	}
}

// UC-06 AC-26: no copy without a positive first revalidation.
func TestCopyGateNoCopyWithoutRevalidation(t *testing.T) {
	moved := matching(repo(1))
	moved.ID = 99
	for name, reply := range map[string]execfake.ReadReply{
		"changed":       {State: moved},
		"network error": {Err: &ports.NetworkError{}},
		"empty result":  {},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, withCopy, 1)
			h.fake.Reads[1] = []execfake.ReadReply{reply}
			report := h.run(context.Background())
			h.copied(1, 0, 0)
			h.counts(1, 1, 0, 0)
			paths(t, report.Entries[0], "", "")
			if report.Entries[0].Outcome != status.Failed {
				t.Errorf("outcome = %v", report.Entries[0].Outcome)
			}
		})
	}
}

// UC-06 AC-26: after a verified copy and matching references, a final read that
// is not positive means no delete, with the copy path reported.
func TestCopyGateFinalRevalidation(t *testing.T) {
	changed := want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
	notCompleted := func(p exec.Phrase) want {
		return want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: p}
	}
	r := repo(1)
	for _, tc := range []struct {
		name  string
		reply execfake.ReadReply
		w     want
	}{
		{"new identifier", read(func(s *ports.RepoState) { s.ID = 99 })(r), changed},
		{"redirect", execfake.ReadReply{Err: httpError(301, "")}, changed},
		{"404", execfake.ReadReply{Err: httpError(404, "")}, changed},
		{"changed visibility", read(func(s *ports.RepoState) { s.Visibility = "private" })(r), changed},
		{"changed fork status", read(func(s *ports.RepoState) { s.IsFork = ports.FlagTrue })(r), changed},
		{"network error", execfake.ReadReply{Err: &ports.NetworkError{}}, notCompleted(exec.PhraseNetwork)},
		{"unknown value", execfake.ReadReply{Err: errors.New("x")}, notCompleted(exec.PhraseUnexpected)},
		{"no result", execfake.ReadReply{}, notCompleted(exec.PhraseUnexpected)},
		{"match with an error", execfake.ReadReply{State: matching(r), Err: timeout()},
			notCompleted(exec.PhraseNetwork)},
		{"401", execfake.ReadReply{Err: ports.ErrRejected},
			want{outcome: status.Failed, reason: exec.ReasonCredentialRejected}},
		{"rate limit", execfake.ReadReply{Err: &ports.RateLimitError{}},
			want{outcome: status.Failed, reason: exec.ReasonRateLimit}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, withCopy, 1)
				h.fake.Reads[1] = []execfake.ReadReply{{State: matching(r)}, tc.reply}
				report := h.run(context.Background())
				check(t, report.Entries[0], tc.w)
				paths(t, report.Entries[0], copyPath(1), "")
				h.copied(1, 1, 1)
				h.counts(1, 2, 0, 0)
				if slices.Contains(h.log, "in flight true") {
					t.Error("a change was announced")
				}
			})
		})
	}
}

// UC-06 AC-06, BR-10: eight copies that do not succeed, then one that does.
func TestCopyResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, withCopy, 9)
		statuses := []ports.CopyStatus{ports.CopyForbidden, ports.CopyForbidden, ports.CopyNotFound,
			ports.CopyLocalError, ports.CopyNetworkError, ports.CopyMismatch, ports.CopyUnclassified, 99}
		for i, s := range statuses {
			h.copier.Copies[int64(i+1)] = []execfake.CopyReply{failedCopy(int64(i+1), s)}
		}
		h.gw.Users = []testfakes.UserReply{userReply("repo", "delete_repo"), {Err: timeout()}}
		report := h.run(context.Background())

		phrases := []exec.Phrase{exec.PhraseForbidden, exec.PhraseForbiddenUndetermined,
			exec.PhraseRepositoryNotFound, exec.PhraseLocal, exec.PhraseNetwork, exec.PhraseVerificationFailed,
			exec.PhraseUnclassified, exec.PhraseUnclassified}
		for i, p := range phrases {
			id := int64(i + 1)
			check(t, report.Entries[i], want{outcome: status.Failed, reason: exec.ReasonCopyFailed,
				phrase: p, text: gitSaid})
			paths(t, report.Entries[i], "", tempFolder(id))
			h.copied(id, 1, 0)
			if h.fake.Count(execfake.MethodChange, id) != 0 {
				t.Errorf("repository %d was deleted without a copy", id)
			}
		}
		// The probes: GET /user and the read for repository 1, GET /user only
		// for repository 2.
		h.probes(2)
		h.counts(1, 2, 0, 0)
		h.counts(2, 1, 0, 0)
		check(t, report.Entries[8], succeeded)
		paths(t, report.Entries[8], copyPath(9), "")
		h.counts(9, 2, 1, 0)
		if report.Stop != (exec.Stop{}) || report.Class() != status.ClassPartial {
			t.Errorf("stop %+v, class %v", report.Stop, report.Class())
		}
	})
}

// UC-06 AC-06, BR-11: repeated unclassified failures do not stop the batch.
func TestCopyRepeatedUnclassified(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, withCopy, 5)
		for id := int64(1); id <= 3; id++ {
			h.copier.Copies[id] = []execfake.CopyReply{failedCopy(id, ports.CopyUnclassified)}
		}
		report := h.run(context.Background())
		for id := int64(4); id <= 5; id++ {
			check(t, report.Entries[id-1], succeeded)
			h.counts(id, 2, 1, 0)
		}
	})
}

// UC-06 AC-06, S-9 and BR-10: the remaining copy results. Nothing but a verified
// copy with a path lets the repository go on.
func TestCopyResultsNotProceeding(t *testing.T) {
	preCheck := func(p ports.PreCheck) ports.CopyResult {
		return ports.CopyResult{Status: ports.CopyPreCheck, PreCheck: p, Text: safe(gitSaid)}
	}
	for _, tc := range []struct {
		name   string
		result ports.CopyResult
		phrase exec.Phrase
		text   string
	}{
		{"path too long", preCheck(ports.PreCheckPathTooLong), "local file system error: path too long", ""},
		{"invalid name", preCheck(ports.PreCheckInvalidName), "local file system error: invalid folder name", ""},
		{"target not empty", preCheck(ports.PreCheckTargetNotEmpty),
			"local file system error: target folder is not empty", ""},
		{"temporary folder exists", preCheck(ports.PreCheckTempExists),
			"local file system error: incomplete copy folder already exists", ""},
		{"outside the destination", preCheck(ports.PreCheckOutsideDestination),
			"local file system error: path outside the destination folder", ""},
		{"unnamed pre-check", preCheck(0), exec.PhraseUnclassified, gitSaid},
		{"unknown pre-check", preCheck(99), exec.PhraseUnclassified, gitSaid},
		{"interrupted", ports.CopyResult{Status: ports.CopyInterrupted, TempFolder: tempFolder(1)},
			exec.PhraseInterrupted, ""},
		{"no result", ports.CopyResult{}, exec.PhraseUnclassified, ""},
		{"path without a status", ports.CopyResult{CopyPath: copyPath(1)}, exec.PhraseUnclassified, ""},
		{"verified without a path", ports.CopyResult{Status: ports.CopyVerified}, exec.PhraseUnclassified, ""},
		{"failure that names a copy path", ports.CopyResult{Status: ports.CopyNetworkError, CopyPath: copyPath(1)},
			exec.PhraseNetwork, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, withCopy, 1)
			h.copier.Copies[1] = []execfake.CopyReply{{Result: tc.result}}
			report := h.run(context.Background())
			check(t, report.Entries[0], want{outcome: status.Failed, reason: exec.ReasonCopyFailed,
				phrase: tc.phrase, text: tc.text})
			paths(t, report.Entries[0], "", tc.result.TempFolder)
			h.copied(1, 1, 0)
			h.counts(1, 1, 0, 0)
			h.probes(0)
		})
	}
}

// UC-06 AC-29, BR-18: a stopping or "changed" result during the copy of
// repository 2 of 3 is never "local copy failed".
func TestCopyStops(t *testing.T) {
	moved := matching(repo(2))
	moved.ID = 99
	for _, tc := range []struct {
		name   string
		status ports.CopyStatus
		probe  []testfakes.UserReply
		second []execfake.ReadReply // reads after the first of repository 2
		w      want
		stops  bool
	}{
		{"git 401", ports.CopyUnauthorized, nil, nil,
			want{outcome: status.Failed, reason: exec.ReasonCredentialRejected}, true},
		{"403 with a global probe", ports.CopyForbidden, []testfakes.UserReply{userReply("repo")}, nil,
			want{outcome: status.Failed, reason: exec.ReasonInsufficientPermission,
				phrase: exec.PhrasePermissionRemoved}, true},
		{"403 and the repository differs", ports.CopyForbidden,
			[]testfakes.UserReply{userReply("repo", "delete_repo")}, []execfake.ReadReply{{State: moved}},
			want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, withCopy, 3)
				h.copier.Copies[2] = []execfake.CopyReply{failedCopy(2, tc.status)}
				h.gw.Users = tc.probe
				h.fake.Reads[2] = append(h.fake.Reads[2][:1], tc.second...)
				report := h.run(context.Background())

				check(t, report.Entries[1], tc.w)
				paths(t, report.Entries[1], "", tempFolder(2))
				h.copied(2, 1, 0)
				h.counts(2, 1+len(tc.second), 0, 0)
				h.probes(len(tc.probe))
				if tc.stops {
					check(t, report.Entries[2], want{outcome: status.NotExecuted, reason: tc.w.reason})
					paths(t, report.Entries[2], "", "")
					h.counts(3, 0, 0, 0)
					h.copied(3, 0, 0)
				} else {
					check(t, report.Entries[2], succeeded)
				}
			})
		})
	}
}

// ADR-0006 item 7c, UC-06 §4.4 row 5 and §4.5: every row of the probes after a
// git 403, during the copy and during the reference check.
func TestGitForbiddenProbes(t *testing.T) {
	const (
		repository = iota + 1
		undetermined
		changed
		stop
	)
	ok := userReply("repo", "delete_repo")
	r := repo(1)
	readState := func(edit func(*ports.RepoState)) *execfake.ReadReply {
		reply := read(edit)(r)
		return &reply
	}
	readErr := func(err error) *execfake.ReadReply { return &execfake.ReadReply{Err: err} }
	for _, tc := range []struct {
		name   string
		user   testfakes.UserReply
		second *execfake.ReadReply // nil: the repository is not read
		result int
		reason exec.Reason // with stop
		phrase exec.Phrase // with stop
	}{
		{"repository matches", ok, readState(func(*ports.RepoState) {}), repository, "", ""},
		{"archived does not matter", ok, readState(func(s *ports.RepoState) { s.IsArchived = ports.FlagTrue }),
			repository, "", ""},
		{"new identifier", ok, readState(func(s *ports.RepoState) { s.ID = 99 }), changed, "", ""},
		{"visibility differs", ok, readState(func(s *ports.RepoState) { s.Visibility = "private" }), changed, "", ""},
		{"fork status differs", ok, readState(func(s *ports.RepoState) { s.IsFork = ports.FlagTrue }), changed, "", ""},
		{"redirect", ok, readErr(httpError(301, "")), changed, "", ""},
		{"404", ok, readErr(httpError(404, "")), changed, "", ""},
		{"incomplete read", ok, readState(func(s *ports.RepoState) { s.IsFork = ports.FlagAbsent }),
			undetermined, "", ""},
		{"read network error", ok, readErr(&ports.NetworkError{}), undetermined, "", ""},
		{"read 500", ok, readErr(httpError(500, "")), undetermined, "", ""},
		{"read 403", ok, readErr(forbidden("no")), undetermined, "", ""},
		{"read unknown error", ok, readErr(errors.New("x")), undetermined, "", ""},
		{"read SSO", ok, readErr(&ports.ForbiddenError{SSO: true}), stop,
			exec.ReasonAccessRestricted, exec.PhraseSSO},
		{"read 401", ok, readErr(ports.ErrRejected), stop, exec.ReasonCredentialRejected, ""},
		{"read untyped 429", ok, readErr(httpError(429, "")), stop, exec.ReasonRateLimit, ""},
		{"user timeout", testfakes.UserReply{Err: timeout()}, nil, undetermined, "", ""},
		{"user 401", testfakes.UserReply{Err: ports.ErrRejected}, nil, stop, exec.ReasonCredentialRejected, ""},
		{"user rate limit", testfakes.UserReply{Err: &ports.RateLimitError{}}, nil, stop, exec.ReasonRateLimit, ""},
		{"user 403", testfakes.UserReply{Err: httpError(403, "")}, nil, stop, exec.ReasonAccessRestricted, ""},
		{"scope removed", userReply("repo"), nil, stop,
			exec.ReasonInsufficientPermission, exec.PhrasePermissionRemoved},
	} {
		for _, step := range []string{execfake.MethodCopy, execfake.MethodCheckReferences} {
			t.Run(step+", "+tc.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					h := newHarness(t, withCopy, 2)
					reason, copied, incomplete, refChecks := exec.ReasonCopyFailed, "", tempFolder(1), 0
					if step == execfake.MethodCopy {
						h.copier.Copies[1] = []execfake.CopyReply{failedCopy(1, ports.CopyForbidden)}
					} else {
						h.copier.Refs[1] = []ports.RefResult{{Status: ports.RefsForbidden, Text: safe(gitSaid)}}
						reason, copied, incomplete, refChecks = exec.ReasonRevalidationFailed, copyPath(1), "", 1
					}
					h.gw.Users = []testfakes.UserReply{tc.user}
					h.fake.Reads[1] = h.fake.Reads[1][:1]
					reads := 1
					if tc.second != nil {
						h.fake.Reads[1] = append(h.fake.Reads[1], *tc.second)
						reads = 2
					}
					report := h.run(context.Background())

					var w want
					switch tc.result {
					case repository:
						w = want{outcome: status.Failed, reason: reason, phrase: exec.PhraseForbidden, text: gitSaid}
					case undetermined:
						w = want{outcome: status.Failed, reason: reason,
							phrase: exec.PhraseForbiddenUndetermined, text: gitSaid}
					case changed:
						w = want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}
					case stop:
						w = want{outcome: status.Failed, reason: tc.reason, phrase: tc.phrase}
					}
					check(t, report.Entries[0], w)
					paths(t, report.Entries[0], copied, incomplete)
					h.copied(1, 1, refChecks)
					h.counts(1, reads, 0, 0)
					h.probes(1)
					if tc.result == stop {
						check(t, report.Entries[1], want{outcome: status.NotExecuted, reason: tc.reason})
						h.counts(2, 0, 0, 0)
					} else {
						check(t, report.Entries[1], succeeded)
					}
				})
			})
		}
	}
}

// UC-06 AC-28 and AC-03: a reference check that does not match means no delete,
// with the copy path reported.
func TestReferenceCheckResults(t *testing.T) {
	notCompleted := func(p exec.Phrase) want {
		return want{outcome: status.Failed, reason: exec.ReasonRevalidationFailed, phrase: p, text: gitSaid}
	}
	for _, tc := range []struct {
		name   string
		status ports.RefStatus
		w      want
	}{
		{"network error", ports.RefsNetworkError, notCompleted(exec.PhraseNetwork)},
		{"not found", ports.RefsNotFound, notCompleted(exec.PhraseRepositoryNotFound)},
		{"local error", ports.RefsLocalError, notCompleted(exec.PhraseLocal)},
		{"unclassified", ports.RefsUnclassified, notCompleted(exec.PhraseUnclassified)},
		{"unknown value", 99, notCompleted(exec.PhraseUnclassified)},
		{"no result", 0, notCompleted(exec.PhraseUnclassified)},
		{"references differ", ports.RefsDiffer,
			want{outcome: status.Failed, reason: exec.ReasonChangedSincePreview}},
		{"interrupted", ports.RefsInterrupted, want{outcome: status.Failed, reason: exec.ReasonInterrupted}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, withCopy, 2)
				h.copier.Refs[1] = []ports.RefResult{{Status: tc.status, Text: safe(gitSaid)}}
				report := h.run(context.Background())
				check(t, report.Entries[0], tc.w)
				paths(t, report.Entries[0], copyPath(1), "")
				h.copied(1, 1, 1)
				h.counts(1, 1, 0, 0)
				h.probes(0)
				check(t, report.Entries[1], succeeded)
				h.counts(2, 2, 1, 0)
			})
		})
	}
}

// UC-06 AC-11: git 401 on the reference check of repository 3 of 5.
func TestReferenceCheckUnauthorizedStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t, withCopy, 5)
		h.copier.Refs[3] = []ports.RefResult{{Status: ports.RefsUnauthorized}}
		report := h.run(context.Background())
		check(t, report.Entries[2], want{outcome: status.Failed, reason: exec.ReasonCredentialRejected})
		paths(t, report.Entries[2], copyPath(3), "")
		for _, id := range []int64{4, 5} {
			check(t, report.Entries[id-1], want{outcome: status.NotExecuted, reason: exec.ReasonCredentialRejected})
			h.counts(id, 0, 0, 0)
			h.copied(id, 0, 0)
		}
		h.counts(3, 1, 0, 0)
		h.probes(0)
		if report.Class() != status.ClassPartial {
			t.Errorf("class = %v", report.Class())
		}
	})
}

// UC-06 §8: the copy path is reported whatever happens to the delete request.
func TestCopyPathKeptAfterTheDelete(t *testing.T) {
	for name, err := range map[string]error{
		"refused":    httpError(409, "no"),
		"ambiguous":  timeout(),
		"batch stop": ports.ErrRejected,
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, withCopy, 1)
				h.fake.Changes[1] = []execfake.ChangeReply{{Err: err}}
				h.fake.States[1] = []execfake.StateReply{{Err: timeout()}}
				report := h.run(context.Background())
				if report.Entries[0].Outcome == status.Succeeded {
					t.Error("succeeded")
				}
				paths(t, report.Entries[0], copyPath(1), "")
				if h.fake.Count(execfake.MethodChange, 1) != 1 {
					t.Error("want exactly one delete request")
				}
			})
		})
	}
}

// BR-10, plan §6.2: the confirmed operation alone decides whether there is a
// copy; a supplied copier is not used otherwise.
func TestNoCopyUnlessConfirmed(t *testing.T) {
	for _, op := range []plan.Operation{toPrivate, deletion} {
		t.Run(op.Kind().String(), func(t *testing.T) {
			h := newHarness(t, op, 1)
			report := h.run(context.Background())
			check(t, report.Entries[0], succeeded)
			paths(t, report.Entries[0], "", "")
			if len(h.copier.Steps) != 0 {
				t.Errorf("copier steps = %v", h.copier.Steps)
			}
		})
	}
}

// panickingCopier announces its temporary folder and panics.
type panickingCopier struct{ *execfake.Copier }

func (panickingCopier) Copy(_ context.Context, _ ports.Secret, r model.RepoSnapshot, _ string,
	onTempFolder func(string)) ports.CopyResult {
	onTempFolder(tempFolder(r.ID))
	panic("copy")
}

// Plan §4.4: the temporary folder is on the entry as soon as the copier
// announces it, so it is known even if the copy never returns.
func TestTemporaryFolderKnownDuringTheCopy(t *testing.T) {
	h := newHarness(t, withCopy, 1)
	entry := exec.Entry{Repo: h.repos[0]}
	cfg := h.config()
	cfg.Copier = panickingCopier{h.copier}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the copier did not panic")
			}
		}()
		exec.ProcessOne(context.Background(), withCopy, &entry, cfg)
	}()
	paths(t, entry, "", tempFolder(1))
}

// QA-V88: a result the executor cannot trust does not erase the temporary
// folder announced during the copy; a known one says what remains.
func TestCopyAnnouncedFolder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result ports.CopyResult
		want   string
	}{
		{"zero result", ports.CopyResult{}, tempFolder(1)},
		{"unknown status", ports.CopyResult{Status: 99}, tempFolder(1)},
		{"verified without a path", ports.CopyResult{Status: ports.CopyVerified}, tempFolder(1)},
		{"unknown status naming a folder", ports.CopyResult{Status: 99, TempFolder: "/other"}, "/other"},
		{"known failure with nothing left", ports.CopyResult{Status: ports.CopyNetworkError}, ""},
		{"unclassified with nothing left", ports.CopyResult{Status: ports.CopyUnclassified}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, withCopy, 1)
			h.copier.Copies[1] = []execfake.CopyReply{{Announce: tempFolder(1), Result: tc.result}}
			report := h.run(context.Background())
			paths(t, report.Entries[0], "", tc.want)
			h.counts(1, 1, 0, 0)
		})
	}
}
