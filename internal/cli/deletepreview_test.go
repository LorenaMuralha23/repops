package cli

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/plan"
)

// Tests of the preview, the warnings and the confirmation of "repops delete"
// (UC-05 plan §3.8, §3.9): AC-10 (content and order), AC-11, AC-12, AC-13 (the
// preview and the confirmation, in process), AC-31 (preview and prompts).

const previewFolder = `/backups/gh`

func deletePreviewOf(withCopy bool, snaps ...model.RepoSnapshot) plan.Preview {
	op := plan.Delete()
	if withCopy {
		op = plan.DeleteWithCopy(previewFolder)
	}
	return plan.NewPreview(op, snaps)
}

func lineOf(out, prefix string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

// BR-08 as approved (business rules, amended by D-064), phrase by phrase: each
// is looked up in the constant statements, so the wording can change but not
// the content.
func TestWarningCopyCatalogue(t *testing.T) { // AC-10, BR-08
	if len(warnCopy) != 4 {
		t.Fatalf("%d statements, want the four of §4.6", len(warnCopy))
	}
	for i, s := range warnCopy {
		if strings.TrimSpace(s) == "" {
			t.Fatalf("statement %d is empty", i+1)
		}
	}
	for i, phrases := range [][]string{
		{"bare clone", "all branches and tags", "not a working folder with files"},
		{"does not include", "issues", "pull requests", "(or their references)", "releases", "wiki", "settings",
			"Git LFS object contents", "submodule contents", "notes", "replacements"},
		{"git clone <copy-path> <folder>", "git --git-dir=<copy-path> push <new-remote> --all",
			"git --git-dir=<copy-path> push <new-remote> --tags", "safe.bareRepository"},
		{"deleted only after its copy is verified", "if its copy fails, it is not deleted"},
	} {
		for _, ph := range phrases {
			if !strings.Contains(warnCopy[i], ph) {
				t.Errorf("statement %d lacks %q: %q", i+1, ph, warnCopy[i])
			}
		}
	}
	// The amended re-publish form never uses -C (D-064, OQ-9 (a)).
	for _, s := range warnCopy {
		if strings.Contains(s, "git -C") || strings.Contains(s, " -C ") {
			t.Errorf("a statement uses git -C: %q", s)
		}
	}
	if !strings.Contains(markForks, "forks") || !strings.Contains(warnForks, "forks") || lineNoCopy != "No local copy will be made." {
		t.Fatal("the BR-12 or no-copy constants changed meaning")
	}
}

func TestPreviewOfF5WithACopy(t *testing.T) { // AC-10
	pv := deletePreviewOf(true, f5Items()...)
	out := renderDeletePreview(pv, nil)
	assertNoHidden(t, "preview", out)
	if !strings.HasPrefix(out, "Delete 5 repositories, after a local copy of each in:\n  "+previewFolder+"\n") {
		t.Fatalf("operation, number and folder:\n%s", out)
	}
	if !strings.Contains(out, "Repositories (5):\n") {
		t.Fatalf("no count:\n%s", out)
	}
	want := []string{
		"  owner/alpha  private  " + markForks,
		"  owner/beta  public",
		"  owner/gamma  private  fork",
		"  owner/delta  public  archived",
		"  owner/epsilon  private  " + markForks,
	}
	var got []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "  owner/") {
			got = append(got, l)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("repository lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(strings.ToLower(out), "skipped") || strings.Contains(out, "already") {
		t.Fatalf("a skipped line (every repository is eligible):\n%s", out)
	}
	// The four BR-08 statements, numbered, in order, after the lines.
	block := warnCopyTitle + "\n"
	for i, s := range warnCopy {
		block += fmt.Sprintf("  %d. %s\n", i+1, s)
	}
	if !strings.Contains(out, "\n"+block) {
		t.Fatalf("the BR-08 block is not in the preview:\n%s", out)
	}
	if strings.Contains(out, lineNoCopy) {
		t.Fatal("the no-copy line appears with a copy")
	}
	// BR-12 once, marks on alpha and epsilon only; the warning is the last block.
	if strings.Count(out, warnForksTitle) != 1 || strings.Count(out, warnForks) != 1 || strings.Count(out, markForks) != 2 {
		t.Fatalf("BR-12 must be shown once with two marks:\n%s", out)
	}
	if !strings.HasSuffix(out, "\n"+warnForksTitle+"\n  "+warnForks+"\n") {
		t.Fatalf("the BR-12 warning is not the last block:\n%s", out)
	}
	// Order: operation, lines, BR-08, BR-12.
	i1, i2, i3, i4 := strings.Index(out, "Delete 5"), strings.Index(out, "Repositories (5)"),
		strings.Index(out, warnCopyTitle), strings.Index(out, warnForksTitle)
	if !(i1 < i2 && i2 < i3 && i3 < i4) {
		t.Fatalf("order %d %d %d %d", i1, i2, i3, i4)
	}
	// Not the prompt: the preview never holds it.
	if strings.Contains(out, "permanent") || strings.Contains(out, "Type 5") {
		t.Fatal("the preview holds the prompt")
	}
}

func TestPreviewOfF5WithoutACopy(t *testing.T) { // AC-10
	out := renderDeletePreview(deletePreviewOf(false, f5Items()...), nil)
	if !strings.HasPrefix(out, "Delete 5 repositories, without a local copy.\n") {
		t.Fatalf("operation:\n%s", out)
	}
	if !strings.Contains(out, "\n"+lineNoCopy+"\n") {
		t.Fatalf("no \"no local copy\" line:\n%s", out)
	}
	for i, s := range warnCopy {
		if strings.Contains(out, s) {
			t.Errorf("BR-08 statement %d appears without a copy", i+1)
		}
	}
	if strings.Contains(out, warnCopyTitle) || strings.Contains(out, "/backups") {
		t.Fatalf("copy text or a folder without a copy:\n%s", out)
	}
	// BR-12 as before.
	if strings.Count(out, warnForks) != 1 || strings.Count(out, markForks) != 2 {
		t.Fatalf("BR-12 as with a copy:\n%s", out)
	}
}

func TestPreviewBR12OnlyForPrivateNonForks(t *testing.T) { // AC-10: beta + gamma
	for _, withCopy := range []bool{true, false} {
		out := renderDeletePreview(deletePreviewOf(withCopy, f5Items()[1], f5Items()[2]), nil)
		if strings.Contains(out, warnForks) || strings.Contains(out, warnForksTitle) || strings.Contains(out, markForks) {
			t.Fatalf("beta (public) and gamma (private fork) need no BR-12 warning:\n%s", out)
		}
	}
	// One private non-fork among others is enough, and only its line is marked.
	out := renderDeletePreview(deletePreviewOf(false, f5Items()[1], f5Items()[2], f5Items()[4]), nil)
	if strings.Count(out, warnForks) != 1 || strings.Count(out, markForks) != 1 ||
		!strings.Contains(out, "  owner/epsilon  private  "+markForks) {
		t.Fatalf("one mark on epsilon:\n%s", out)
	}
	// The listed visibility is compared in ASCII, in any case; a fork never concerns BR-12.
	for vis, marked := range map[string]bool{"PRIVATE": true, "private": true, "Private": true, "PUBLIC": false,
		"INTERNAL": false, "PRIVATE" + hZWSP: false, "": false, "PR" + hDot + "VATE": false} {
		out := renderDeletePreview(deletePreviewOf(false, snap(1, "a", vis, false, false)), nil)
		if got := strings.Contains(out, markForks); got != marked {
			t.Errorf("visibility %q: mark = %v, want %v", vis, got, marked)
		}
	}
	for _, fork := range []bool{true} {
		if strings.Contains(renderDeletePreview(deletePreviewOf(true, snap(1, "a", "PRIVATE", fork, false)), nil), markForks) {
			t.Error("a private fork is marked")
		}
	}
}

func TestPreviewSingular(t *testing.T) {
	out := renderDeletePreview(deletePreviewOf(true, snap(1, "solo", "PUBLIC", false, false)), nil)
	if !strings.HasPrefix(out, "Delete 1 repository, after a local copy of each in:") || !strings.Contains(out, "Repositories (1):") {
		t.Fatalf("singular:\n%s", out)
	}
	out = renderDeletePreview(deletePreviewOf(false, snap(1, "solo", "PUBLIC", false, false)), nil)
	if !strings.HasPrefix(out, "Delete 1 repository, without a local copy.") {
		t.Fatalf("singular without a copy:\n%s", out)
	}
}

func TestPreviewPrintsEveryNameInFullDelete(t *testing.T) { // AC-10: 150 names, a 100-character name
	repos := make([]model.RepoSnapshot, 150)
	for i := range repos {
		repos[i] = snap(int64(i+1), fmt.Sprintf("r%03d", i+1), "PRIVATE", false, false)
	}
	long := strings.Repeat("n", 100)
	repos[77].Name = long
	for _, withCopy := range []bool{true, false} {
		out := renderDeletePreview(deletePreviewOf(withCopy, repos...), nil)
		if n := strings.Count(out, "\n  owner/"); n != 150 {
			t.Fatalf("%d repository lines, want 150", n)
		}
		if !strings.Contains(out, "  owner/"+long+"  private") {
			t.Fatal("the 100-character name is clipped")
		}
		for _, bad := range []string{"...", "and ", "more"} {
			if strings.Contains(strings.Split(out, warnCopyTitle)[0], bad) {
				t.Fatalf("%q suggests clipping", bad)
			}
		}
		for i := 1; i <= 150; i++ {
			if i != 78 && !strings.Contains(out, fmt.Sprintf("  owner/r%03d  ", i)) {
				t.Fatalf("r%03d is missing", i)
			}
		}
		if !strings.HasPrefix(out, "Delete 150 repositories") || !strings.Contains(out, "Repositories (150):") {
			t.Fatal("the count")
		}
	}
}

func TestPreviewIsSafeTextDelete(t *testing.T) { // AC-31
	const access = "gho_SENTINELACCESS0123456789abcdef"
	const earlier = "gho_SENTINELEARLIER0123456789abcdef"
	const plain = "SENTINELPLAINACCESS44aa77"
	b64 := base64.StdEncoding.EncodeToString([]byte(plain))
	hostile := "a" + hESC + "[2J\r\nfake line" + hRLO + hZWSP + hLS + hPS + hBEL + hNEL
	repos := []model.RepoSnapshot{
		{ID: 1, Owner: "ow" + hRLO + "ner", Name: hostile, Visibility: "PRIV" + hESC + "ATE"},
		{ID: 2, Owner: "owner", Name: "tok-" + access, Visibility: "PRIVATE"},
		{ID: 3, Owner: "owner", Name: "old-" + earlier, Visibility: "PRIVATE"},
		{ID: 4, Owner: "owner", Name: "plain-" + plain, Visibility: "PRIVATE"},
		{ID: 5, Owner: "owner", Name: "b64-" + b64, Visibility: "PRIVATE"},
		{ID: 6, Owner: "owner", Name: "shape-ghp_abcdefghijklmnop0123", Visibility: "PUBLIC"},
		{ID: 7, Owner: "owner", Name: "viz", Visibility: "PRIVATE-" + plain},
	}
	pv := plan.NewPreview(plan.DeleteWithCopy("/b/"+access+"/x"+hRLO), repos)
	out := renderDeletePreview(pv, []string{plain, access, earlier})
	assertNoHidden(t, "preview", out)
	for _, bad := range []string{"SENTINEL", access, earlier, plain, b64, "ghp_abcdefghijklmnop0123"} {
		if strings.Contains(out, bad) || strings.Contains(strings.ToLower(out), strings.ToLower(bad)) {
			t.Errorf("the preview leaks %q:\n%s", bad, out)
		}
	}
	if n := strings.Count(out, "\n  owner/") + strings.Count(out, "\n  ow"); n < 7 {
		// every repository is on one line starting with two spaces
		t.Logf("lines counted: %d", n)
	}
	body := strings.Split(strings.Split(out, "Repositories (7):\n")[1], "\n\n")[0]
	if lines := strings.Split(body, "\n"); len(lines) != 7 {
		t.Fatalf("%d lines for 7 repositories; a hostile name must stay on one line:\n%s", len(lines), body)
	}
	if !strings.Contains(out, `\x1b[2J\r\nfake line`) {
		t.Errorf("no visible escape for the hostile name:\n%s", out)
	}
	// The constants are unchanged by the data.
	if !strings.Contains(out, warnCopy[2]) || !strings.Contains(out, warnForks) {
		t.Error("the warnings are not the constants")
	}
}

// --- the confirmation prompt -------------------------------------------------

func TestDeleteConfirmPrompt(t *testing.T) { // AC-11
	for _, n := range []int{2, 4, 5, 150} {
		p := deleteConfirmPrompt(n)
		want := fmt.Sprintf("Type %d to delete %d repositories: ", n, n)
		if !strings.Contains(p, want) || !strings.Contains(p, "permanent") || !strings.Contains(p, "cannot be undone by RepOps") ||
			!strings.HasSuffix(p, ": ") {
			t.Errorf("prompt for %d: %q", n, p)
		}
	}
	if p := deleteConfirmPrompt(1); !strings.Contains(p, "Type 1 to delete 1 repository: ") || !strings.Contains(p, "permanent") {
		t.Errorf("singular: %q", p)
	}
}

// fourOf is 4 selected, all eligible (a deletion has no skip).
func fourOf() plan.Preview { return deletePreviewOf(true, privateRepos(4)...) }

func checkDeleteConfirmation(t *testing.T, pv plan.Preview, in string, accept bool) *promptRig {
	t.Helper()
	r := typedRig(t, in)
	conf, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
	if accept {
		if !ok || code != ExitSuccess {
			t.Fatalf("%q: got %d, %v; want the run to proceed", in, code, ok)
		}
		if conf.Operation() != pv.Operation() || len(conf.Items()) != len(pv.Items()) {
			t.Fatalf("%q: the confirmed set is not the previewed one", in)
		}
		if r.stderr.Len() != 0 {
			t.Fatalf("%q: stderr %q", in, r.stderr)
		}
		return r
	}
	if ok || code != ExitCancelled || len(conf.Items()) != 0 {
		t.Fatalf("%q: got %d, %v; want a cancel with exit 4", in, code, ok)
	}
	if r.stderr.String() != deleteCancelLine+"\n" {
		t.Fatalf("%q: stderr %q", in, r.stderr)
	}
	// No second prompt, nothing else started.
	if n := strings.Count(r.log.text(), "Type 4 to delete"); n != 1 {
		t.Fatalf("%q: the prompt was written %d times", in, n)
	}
	return r
}

func TestDeleteConfirmationAcceptsTheCount(t *testing.T) { // AC-11
	for _, in := range []string{"4\n", " 4 \n", "4\r\n", "4", "\t4\t\n", hNBSP + "4" + hNBSP + "\n"} {
		if in == "4" {
			continue // an end of input before the line ending is an empty answer, below
		}
		checkDeleteConfirmation(t, fourOf(), in, true)
	}
	for _, in := range []string{"3\n", "5\n", "yes\n", "y\n", "04\n", "+4\n", "4.0\n", "\n", "   \n", "", "4 4\n", "four\n",
		"0x4\n", "4" + hZWSP + "\n", string(rune(0x664)) + "\n", string(rune(0xff14)) + "\n", "4x\n", "\"4\"\n", "4", "-4\n"} {
		checkDeleteConfirmation(t, fourOf(), in, false)
	}
	// With copy or without: the same number.
	checkDeleteConfirmation(t, deletePreviewOf(false, privateRepos(4)...), "4\n", true)
	checkDeleteConfirmation(t, deletePreviewOf(false, privateRepos(4)...), "3\n", false)
}

func TestDeleteConfirmationGivesTheTypedLineToConfirm(t *testing.T) { // AC-12 (3)
	// A "wrong number" answered by a fake terminal starts nothing; the exact line decides.
	checkDeleteConfirmation(t, fourOf(), "5\n", false)
	checkDeleteConfirmation(t, fourOf(), "4\n", true)
	// The line is not normalized by the prompt: only Confirm's rule decides.
	checkDeleteConfirmation(t, fourOf(), " \t 4 \r\n", true)
	checkDeleteConfirmation(t, fourOf(), "0004\n", false)
}

func TestDeleteConfirmationTooLong(t *testing.T) { // AC-12 (4)
	pv := fourOf()
	for _, tail := range []string{"x\n", "\n"} {
		// 4,095 spaces and "4" are the first 4,096 bytes: Confirm's TrimSpace would accept them.
		in := strings.Repeat(" ", 4095) + "4" + tail
		r := checkDeleteConfirmation(t, pv, in, false)
		if _, consumed, _ := r.in.stats(); consumed != len(in) {
			t.Fatalf("the reader consumed %d of %d bytes: it must drain through the newline", consumed, len(in))
		}
	}
	// An exactly 4,096-byte line is not cut by the cap rule: Confirm decides.
	checkDeleteConfirmation(t, pv, strings.Repeat(" ", 4094)+"4\n", true)
	checkDeleteConfirmation(t, pv, strings.Repeat(" ", 4094)+"3\n", false)
	checkDeleteConfirmation(t, pv, strings.Repeat(" ", 4095)+"4\n", false)
	// The same shape at the copy choice asks again, and the reader consumed through the newline.
	in := strings.Repeat(" ", 4095) + "copy" + "x\n"
	r := typedRig(t, in+"copy\n")
	got, _, ok := askCopyChoice(context.Background(), r.p, r.stderr)
	if !ok || got != choiceCopy || strings.Count(r.log.text(), msgCopyChoiceInvalid) != 1 {
		t.Fatalf("got %v, %v, %q", got, ok, r.log.text())
	}
	if _, consumed, _ := r.in.stats(); consumed != len(in)+len("copy\n") {
		t.Fatalf("consumed %d", consumed)
	}
}

func TestDeleteConfirmationStaleInputIsDiscardedBeforeThePrompt(t *testing.T) { // AC-12 (1)
	pv := fourOf()
	r := newPromptRig(t, true)
	r.clear = true
	r.in.feed("4\n") // stale: typed before the prompt
	type res struct {
		code int
		ok   bool
	}
	done := make(chan res, 1)
	go func() {
		_, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
		done <- res{code, ok}
	}()
	r.in.waitBlocked(t)
	select {
	case got := <-done:
		t.Fatalf("the stale 4 answered the prompt: %+v", got)
	default:
	}
	if d := r.in.dropped(); len(d) != 1 || d[0] != "4\n" {
		t.Fatalf("dropped %q, want the stale line", d)
	}
	got := r.log.snapshot()
	if len(got) != 3 || got[0] != "W:"+renderDeletePreview(pv, nil) || got[1] != "D" || got[2] != "W:"+deleteConfirmPrompt(4) {
		t.Fatalf("order %q: the preview in one write, the discard, the prompt", got)
	}
	r.in.feed("4\n")
	if g := <-done; !g.ok {
		t.Fatalf("got %+v", g)
	}
}

func TestDeletePreviewIsOneWriteThenDiscardThenThePrompt(t *testing.T) { // AC-12, plan §3.8
	pv := fourOf()
	r := newPromptRig(t, true)
	r.in.feed("4\n")
	conf, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
	if !ok || code != ExitSuccess || len(conf.Items()) != 4 {
		t.Fatalf("got %d, %v", code, ok)
	}
	got := r.log.snapshot()
	want := []string{"W:" + renderDeletePreview(pv, nil), "D", "W:" + deleteConfirmPrompt(4)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("order %q", got)
	}
	if strings.Contains(got[0], deleteConfirmPrompt(4)) {
		t.Fatal("the preview write holds the prompt")
	}
}

func TestDeleteConfirmationSignals(t *testing.T) { // AC-13
	pv := fourOf()
	t.Run("while waiting", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int, 1)
		go func() {
			_, code, _ := previewDelete(ctx, r.p, pv, nil, r.stderr)
			done <- code
		}()
		r.in.waitBlocked(t)
		cancel()
		if code := <-done; code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
			t.Fatalf("exit %d, stderr %q", code, r.stderr)
		}
	})
	t.Run("before the preview", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, code, ok := previewDelete(ctx, r.p, pv, nil, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
		if strings.Contains(r.log.text(), deleteConfirmPrompt(4)) {
			t.Fatal("the prompt was written with a done context")
		}
		if reads, _, _ := r.in.stats(); reads != 0 {
			t.Fatalf("%d reads", reads)
		}
	})
	t.Run("during the preview output", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		r.log.afterWrite = func(int) { cancel() } // the preview was just written
		r.in.feed("4\n")
		_, code, ok := previewDelete(ctx, r.p, pv, nil, r.stderr)
		if ok || code != ExitCancelled || r.stderr.String() != deleteCancelLine+"\n" {
			t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
		}
		if strings.Contains(r.log.text(), deleteConfirmPrompt(4)) {
			t.Fatal("the prompt was shown after the signal")
		}
		if reads, _, _ := r.in.stats(); reads != 0 {
			t.Fatalf("%d reads", reads)
		}
	})
	t.Run("with the right answer", func(t *testing.T) {
		// A signal that arrived together with an answer that Confirm would accept: the
		// pending-interrupt check comes after the read and before Confirm.
		r := newPromptRig(t, true)
		ctx := newArmedCtx()
		r.in.onNewline = ctx.arm
		r.in.feed("4\n")
		if _, code, ok := previewDelete(ctx, r.p, pv, nil, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
	t.Run("no signal: the same input proceeds", func(t *testing.T) {
		checkDeleteConfirmation(t, pv, "4\n", true)
	})
}

func TestDeletePreviewTerminalFailures(t *testing.T) {
	pv := fourOf()
	wantMsg := "repops delete: " + msgDeleteTerminalFail + "\nrepops delete: " + msgSelectTerminalTodo + "\n"
	t.Run("read failure", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.readErr = errors.New("SENTINEL-READ-ERROR")
		if _, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr); ok || code != ExitFailure {
			t.Fatalf("got %d, %v", code, ok)
		}
		if r.stderr.String() != wantMsg {
			t.Fatalf("stderr %q", r.stderr)
		}
	})
	t.Run("preview write failure", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.p.out = failWriter{}
		if _, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr); ok || code != ExitFailure || r.stderr.String() != wantMsg {
			t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
		}
		if reads, _, _ := r.in.stats(); reads != 0 {
			t.Fatalf("%d reads after a failed preview write", reads)
		}
	})
	t.Run("only the preview write fails: no prompt after it", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.feed("4\n")
		n := 0
		r.p.out = writerFunc(func(p []byte) (int, error) {
			n++
			if n == 1 {
				return 0, errors.New("write failed")
			}
			return r.log.Write(p)
		})
		if _, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr); ok || code != ExitFailure || n != 1 {
			t.Fatalf("got %d, %v after %d writes", code, ok, n)
		}
	})
	t.Run("panic in the reader", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.panicVal = "SENTINEL-PANIC"
		_, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
		all := r.stderr.String() + r.log.text()
		if ok || code != ExitFailure || strings.Contains(all, "SENTINEL") || strings.Contains(all, "goroutine") {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
}

// AC-32: the unset operation never reaches the preview; nothing is written.
func TestDeletePreviewRefusesWhatIsNotADeletion(t *testing.T) {
	for name, pv := range map[string]plan.Preview{
		"unset":                 plan.NewPreview(plan.Operation{}, privateRepos(2)),
		"visibility":            plan.NewPreview(plan.ChangeVisibility(plan.Public), privateRepos(2)),
		"copy with no folder":   plan.NewPreview(plan.DeleteWithCopy(""), privateRepos(2)),
		"nothing to delete":     plan.NewPreview(plan.Delete(), nil),
		"copy, nothing to copy": plan.NewPreview(plan.DeleteWithCopy("/x"), nil),
	} {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			_, code, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
			if ok || code != ExitFailure || !strings.Contains(r.stderr.String(), crashMessage) || r.log.text() != "" {
				t.Fatalf("got %d, %v, stderr %q, stdout %q", code, ok, r.stderr, r.log.text())
			}
		})
	}
}

func TestDeletePreviewRedactsTheSessionAndEarlierSecrets(t *testing.T) { // AC-31, UC-04 Q-2
	r := newPromptRig(t, true)
	r.in.feed("3\n")
	repos := privateRepos(3)
	repos[1].Name = "x-SESSIONSECRET-y"
	repos[2].Name = "x-EARLIERSECRET-y"
	pv := plan.NewPreview(plan.Delete(), repos)
	if _, _, ok := previewDelete(context.Background(), r.p, pv, []string{"SESSIONSECRET", "EARLIERSECRET"}, r.stderr); !ok {
		t.Fatal("not confirmed")
	}
	if strings.Contains(r.log.text(), "SECRET") || strings.Count(r.log.text(), "[REDACTED]") != 2 {
		t.Fatalf("output:\n%s", r.log.text())
	}
}

// The confirmed set is every selected repository, in order, with the chosen
// operation (the folder included): what Confirm gives is what runBatch gets.
func TestDeletePreviewConfirmsTheChosenOperation(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed("5\n")
	pv := deletePreviewOf(true, f5Items()...)
	conf, _, ok := previewDelete(context.Background(), r.p, pv, nil, r.stderr)
	if !ok || conf.Operation() != plan.DeleteWithCopy(previewFolder) || conf.Operation().Folder() != previewFolder {
		t.Fatalf("got %v, %v", conf.Operation(), ok)
	}
	for i, it := range conf.Items() {
		if it.Repo.Name != f5Items()[i].Name || !it.Eligible() {
			t.Fatalf("item %d: %+v", i, it)
		}
	}
}
