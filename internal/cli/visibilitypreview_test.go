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

// Tests of the preview, the warnings and the prompts of UC-04 (plan §6): AC-03
// to AC-09, AC-11, AC-13 (in process) and AC-21 (preview and prompts).

const cancelLine = "repops visibility: " + msgVisibilityCancelled

// typedRig feeds input as typed text and ends the input after it, so a prompt
// that reads more than it should gets end of input instead of hanging.
func typedRig(t *testing.T, input string) *promptRig {
	t.Helper()
	r := newPromptRig(t, true)
	r.in.feed(input)
	r.in.close()
	return r
}

// --- the preview text --------------------------------------------------------

func warnBlock(title string, statements []string) string {
	var b strings.Builder
	b.WriteString(title + "\n")
	for i, s := range statements {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, s)
	}
	return b.String()
}

func TestWarningCatalogue(t *testing.T) { // AC-04, AC-05, spec §4.5
	if len(warnPublic) != 4 || len(warnPrivate) != 3 {
		t.Fatalf("%d public and %d private statements, want 4 and 3", len(warnPublic), len(warnPrivate))
	}
	for i, s := range warnPublic {
		if strings.TrimSpace(s) == "" {
			t.Fatalf("public statement %d is empty", i+1)
		}
	}
	// D-060: statement 2 names the Actions history and logs.
	if !strings.Contains(warnPublic[1], "GitHub Actions history and logs") || !strings.Contains(warnPublic[1], "secrets") {
		t.Fatalf("public statement 2 lacks the Actions history and logs: %q", warnPublic[1])
	}
	if !strings.Contains(warnPublic[0], "commit history") || !strings.Contains(warnPublic[2], "does not check") ||
		!strings.Contains(warnPublic[3], "cannot be undone") {
		t.Fatalf("public statements 1, 3 or 4 changed meaning: %q", warnPublic)
	}
	if !strings.Contains(warnPrivate[0], "Stars and watchers") || !strings.Contains(warnPrivate[0], "forks") ||
		!strings.Contains(warnPrivate[1], "GitHub Pages") || !strings.Contains(warnPrivate[2], "custom domain") {
		t.Fatalf("private statements changed meaning: %q", warnPrivate)
	}
}

func TestPreviewForPublicHasTheFourStatementsAndNotThePrivateOnes(t *testing.T) { // AC-04, AC-05
	out := renderPreview(previewOf(plan.Public, fixtureF4()[:2]...), nil)
	for _, want := range []string{
		"Make 2 repositories public.", "Will change (2):",
		"  owner/alpha  (now private)\n", "  owner/beta  (now private)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q missing in:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, warnBlock(warnPublicTitle, warnPublic[:])) {
		t.Errorf("the public warnings are not the last block:\n%s", out)
	}
	for _, s := range warnPrivate {
		if strings.Contains(out, s) {
			t.Errorf("a private statement appears in the public preview: %q", s)
		}
	}
	if strings.Contains(out, warnPrivateTitle) || strings.Contains(out, "Skipped") {
		t.Errorf("unexpected block in:\n%s", out)
	}
}

func TestPreviewForPrivateHasTheThreeStatementsAndNotThePublicOnes(t *testing.T) { // AC-05
	out := renderPreview(previewOf(plan.Private, fixtureF4()[2]), nil)
	if !strings.Contains(out, "Make 1 repository private.") || !strings.Contains(out, "  owner/gamma  (now public)\n") {
		t.Errorf("unexpected preview:\n%s", out)
	}
	if !strings.HasSuffix(out, warnBlock(warnPrivateTitle, warnPrivate[:])) {
		t.Errorf("the private warnings are not the last block:\n%s", out)
	}
	for _, s := range warnPublic {
		if strings.Contains(out, s) {
			t.Errorf("a public statement appears in the private preview: %q", s)
		}
	}
	if strings.Contains(out, warnPublicTitle) {
		t.Error("the public title appears in the private preview")
	}
}

// sectionLines returns the lines of the block that starts with header, up to
// the next empty line.
func sectionLines(out, header string) []string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, header) {
			var got []string
			for _, m := range lines[i+1:] {
				if m == "" {
					break
				}
				got = append(got, m)
			}
			return got
		}
	}
	return nil
}

func TestPreviewEligibilityTablesOfF4(t *testing.T) { // AC-06, BR-13
	const fork = "fork: visibility cannot be changed"
	cases := []struct {
		target   plan.Visibility
		eligible []string
		skipped  []string
	}{
		{plan.Private,
			[]string{"  owner/gamma  (now public)"},
			[]string{"  owner/alpha  already private", "  owner/beta  already private", "  owner/delta  " + fork,
				"  owner/epsilon  archived", "  owner/zeta  already private", "  owner/eta  already private"}},
		{plan.Public,
			[]string{"  owner/alpha  (now private)", "  owner/beta  (now private)"},
			[]string{"  owner/gamma  already public", "  owner/delta  already public", "  owner/epsilon  already public",
				"  owner/zeta  " + fork, "  owner/eta  " + fork}},
	}
	for _, c := range cases {
		t.Run(c.target.String(), func(t *testing.T) {
			out := renderPreview(previewOf(c.target, fixtureF4()...), nil)
			if got := sectionLines(out, "Will change"); strings.Join(got, "|") != strings.Join(c.eligible, "|") {
				t.Errorf("eligible %q, want %q", got, c.eligible)
			}
			if got := sectionLines(out, "Skipped"); strings.Join(got, "|") != strings.Join(c.skipped, "|") {
				t.Errorf("skipped %q, want %q", got, c.skipped)
			}
			// Eligible, then skipped, then the warnings next to the prompt (S-3).
			i, j, k := strings.Index(out, "Will change"), strings.Index(out, "Skipped"), strings.Index(out, "Warnings for")
			if !(0 <= i && i < j && j < k) {
				t.Errorf("order of the blocks: %d, %d, %d", i, j, k)
			}
		})
	}
}

func TestPreviewFR17Fixture(t *testing.T) { // AC-06 last sentence
	snaps := []model.RepoSnapshot{
		snap(1, "pub", "PUBLIC", false, false), snap(2, "priv", "PRIVATE", false, false),
		snap(3, "frk", "PUBLIC", true, false), snap(4, "arc", "PUBLIC", false, true),
	}
	out := renderPreview(previewOf(plan.Private, snaps...), nil)
	if got := sectionLines(out, "Will change"); len(got) != 1 || got[0] != "  owner/pub  (now public)" {
		t.Errorf("eligible %q", got)
	}
	want := []string{"  owner/priv  already private", "  owner/frk  fork: visibility cannot be changed", "  owner/arc  archived"}
	if got := sectionLines(out, "Skipped"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("skipped %q, want %q", got, want)
	}
}

func TestPreviewPrintsEveryNameInFull(t *testing.T) { // AC-04: 150 eligible, a 100-character name
	repos := privateRepos(150)
	long := strings.Repeat("n", 100)
	repos[76].Name = long
	out := renderPreview(previewOf(plan.Public, repos...), nil)
	lines := sectionLines(out, "Will change (150):")
	if len(lines) != 150 {
		t.Fatalf("%d eligible lines, want 150", len(lines))
	}
	for i, r := range repos {
		if want := "  owner/" + r.Name + "  (now private)"; lines[i] != want {
			t.Fatalf("line %d is %q, want %q", i, lines[i], want)
		}
	}
	if !strings.Contains(out, "Make 150 repositories public.") {
		t.Error("the count is missing")
	}
	if strings.Contains(out, "more") || strings.Contains(out, "...") {
		t.Error("the preview clips or summarizes names")
	}
}

func TestPreviewShowsAnUnexpectedListedVisibility(t *testing.T) { // OQ-5
	out := renderPreview(previewOf(plan.Public, snap(1, "x", "INTERNAL", false, false)), nil)
	if !strings.Contains(out, "  owner/x  (now internal)\n") {
		t.Fatalf("an unexpected value must be shown, lower-cased:\n%s", out)
	}
}

func TestPreviewWithNothingEligibleHasNoWarning(t *testing.T) { // AC-07, FR-39, S-4
	cases := map[string][]model.RepoSnapshot{
		"all already in the target": {snap(1, "a", "PUBLIC", false, false), snap(2, "b", "PUBLIC", false, false)},
		"all forks":                 {snap(1, "a", "PRIVATE", true, false), snap(2, "b", "PRIVATE", true, false)},
		"all archived":              {snap(1, "a", "PRIVATE", false, true), snap(2, "b", "PRIVATE", false, true)},
		"a mixture": {snap(1, "a", "PUBLIC", false, false), snap(2, "b", "PRIVATE", true, false),
			snap(3, "c", "PRIVATE", false, true)},
	}
	for name, repos := range cases {
		t.Run(name, func(t *testing.T) {
			out := renderPreview(previewOf(plan.Public, repos...), nil)
			if !strings.HasSuffix(out, msgNothingToChange+"\n") {
				t.Errorf("the one closing line is missing:\n%s", out)
			}
			for _, s := range append(warnPublic[:], warnPrivate[:]...) {
				if strings.Contains(out, s) {
					t.Errorf("a warning is shown with nothing eligible: %q", s)
				}
			}
			if strings.Contains(out, "Warnings for") || strings.Contains(out, "Will change") || strings.Contains(out, "Make ") {
				t.Errorf("unexpected block:\n%s", out)
			}
			if n := len(sectionLines(out, "Skipped")); n != len(repos) {
				t.Errorf("%d skipped lines, want %d", n, len(repos))
			}
		})
	}
}

func TestConfirmPrompts(t *testing.T) { // §6.3, AC-08 last sentence
	three := previewOf(plan.Public, privateRepos(3)...)
	if got, want := confirmPrompt(three), "3 repositories will become public; type 3 to confirm: "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := confirmPrompt(previewOf(plan.Public, privateRepos(1)...)), "1 repository will become public; type 1 to confirm: "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	pub := []model.RepoSnapshot{snap(1, "a", "PUBLIC", false, false), snap(2, "b", "PUBLIC", false, false)}
	if got, want := confirmPrompt(previewOf(plan.Private, pub...)), "2 repositories will become private; continue? [y/N] "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := confirmPrompt(previewOf(plan.Private, pub[0])), "1 repository will become private; continue? [y/N] "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// The prompt counts the eligible, not the selected (5 selected, 3 eligible).
	mixed := append(privateRepos(3), snap(10, "p", "PUBLIC", false, false), snap(11, "q", "PRIVATE", true, false))
	if got := confirmPrompt(previewOf(plan.Public, mixed...)); !strings.Contains(got, "3 repositories") || strings.Contains(got, "5") {
		t.Errorf("prompt %q counts the wrong set", got)
	}
}

// AC-21 (preview): hostile text and credentials in names, owners and the
// listed visibility never reach the output raw; one line per repository.
func TestPreviewIsSafeText(t *testing.T) {
	const access = "gho_SENTINELACCESS0123456789abcdef"
	const plain = "SENTINELPLAINACCESS44aa77"
	b64 := base64.StdEncoding.EncodeToString([]byte(plain))
	hostileName := "a" + hESC + "[2J\r\nfake line" + hRLO + hZWSP + hLS + hPS + hBEL + hNEL
	repos := []model.RepoSnapshot{
		{ID: 1, Owner: "ow" + hRLO + "ner", Name: hostileName, Visibility: "PRIV" + hESC + "ATE"},
		{ID: 2, Owner: "owner", Name: "tok-" + access, Visibility: "PRIVATE"},
		{ID: 3, Owner: "owner", Name: "plain-" + plain, Visibility: "PRIVATE"},
		{ID: 4, Owner: "owner", Name: "b64-" + b64, Visibility: "PRIVATE"},
		{ID: 5, Owner: "owner", Name: "shape-ghp_abcdefghijklmnop0123", Visibility: "PRIVATE"},
		{ID: 6, Owner: "owner", Name: "skipped" + hRLO + "\n" + hESC, Visibility: "PUBLIC"},
		// A secret in the listed visibility, in capitals: redacted before the value is lower-cased.
		{ID: 7, Owner: "owner", Name: "viz", Visibility: "PRIVATE-" + plain},
	}
	out := renderPreview(previewOf(plan.Public, repos...), []string{plain, access})
	assertNoHidden(t, "preview", out)
	for _, bad := range []string{"SENTINEL", access, plain, b64, "ghp_abcdefghijklmnop0123"} {
		if strings.Contains(out, bad) || strings.Contains(strings.ToLower(out), strings.ToLower(bad)) {
			t.Errorf("the preview leaks %q:\n%s", bad, out)
		}
	}
	if n := strings.Count(out, "(now "); n != 6 {
		t.Errorf("%d eligible lines, want 6 (one per repository):\n%s", n, out)
	}
	if got := sectionLines(out, "Skipped"); len(got) != 1 || !strings.HasSuffix(got[0], "already public") {
		t.Errorf("skipped lines %q: the hostile name must stay on one line", got)
	}
	// The visible escapes show that something was there.
	if !strings.Contains(out, `\x1b[2J\r\nfake line`) {
		t.Errorf("no visible escape for the hostile name:\n%s", out)
	}
	// The warnings are constants, unchanged by the data.
	if !strings.HasSuffix(out, warnBlock(warnPublicTitle, warnPublic[:])) {
		t.Error("the warnings are not the constant block")
	}
}

// --- the target prompt (AC-03) ---------------------------------------------

func TestAskTargetAcceptsPublicAndPrivate(t *testing.T) {
	cases := []struct {
		in   string
		want plan.Visibility
	}{
		{"public\n", plan.Public}, {"PUBLIC\n", plan.Public}, {" private \n", plan.Private},
		{"Private\n", plan.Private}, {"public\r\n", plan.Public}, {"pUbLiC\n", plan.Public},
		{"\t private\t\r\n", plan.Private},
		// strings.TrimSpace is the plan's rule (§3.4): it also removes U+00A0.
		{hNBSP + "public" + hNBSP + "\n", plan.Public},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%q", c.in), func(t *testing.T) {
			r := typedRig(t, c.in)
			got, code, ok := askTarget(context.Background(), r.p, r.stderr)
			if !ok || got != c.want || code != ExitSuccess {
				t.Fatalf("got %v, %d, %v", got, code, ok)
			}
			if r.stderr.Len() != 0 || strings.Contains(r.log.text(), msgTargetInvalid) {
				t.Fatalf("a message was printed: stderr %q stdout %q", r.stderr, r.log.text())
			}
		})
	}
}

func TestAskTargetAsksAgainOnATypoAndKeepsGoing(t *testing.T) {
	cyrA := string(rune(0x430))
	bad := []string{"publik", "both", "1", "publi c", "public private", "pub", "PUBL" + hDot + "C", "PR" + hDot + "VATE",
		"p" + cyrA + "blic", "publ" + string(rune(0x131)) + "c", "pr" + string(rune(0x131)) + "vate", "public" + hZWSP,
		"\"public\"", "yes"}
	for _, b := range bad {
		t.Run(fmt.Sprintf("%q", b), func(t *testing.T) {
			r := typedRig(t, b+"\nprivate\n")
			got, code, ok := askTarget(context.Background(), r.p, r.stderr)
			if !ok || got != plan.Private || code != ExitSuccess {
				t.Fatalf("got %v, %d, %v", got, code, ok)
			}
			out := r.log.text()
			if strings.Count(out, msgTargetInvalid+"\n") != 1 || strings.Count(out, promptTarget) != 2 {
				t.Fatalf("stdout must hold one message and two prompts:\n%q", out)
			}
			// The message is part of the dialogue (SI-3): never on standard error.
			if r.stderr.Len() != 0 {
				t.Fatalf("stderr %q", r.stderr)
			}
			// A discard before each prompt (S-6), the message between the prompts.
			if r.log.discards() != 2 {
				t.Fatalf("%d discards, want one before each of the two prompts", r.log.discards())
			}
			want := []string{"D", "W:" + promptTarget, "W:" + msgTargetInvalid + "\n", "D", "W:" + promptTarget}
			if got := r.log.snapshot(); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Fatalf("order %q, want %q", got, want)
			}
		})
	}
}

func TestAskTargetAsksAgainWithoutLimit(t *testing.T) { // A-3
	r := typedRig(t, strings.Repeat("publik\n", 200)+"public\n")
	if got, _, ok := askTarget(context.Background(), r.p, r.stderr); !ok || got != plan.Public {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestAskTargetTooLongIsInvalidInputAndAsksAgain(t *testing.T) { // QA-P4-1
	over := strings.Repeat(" ", 4095) + "public" + "x\n"
	r := typedRig(t, over+"private\n")
	got, code, ok := askTarget(context.Background(), r.p, r.stderr)
	if !ok || got != plan.Private || code != ExitSuccess {
		t.Fatalf("got %v, %d, %v; the prefix of an over-long line must not answer", got, code, ok)
	}
	if strings.Count(r.log.text(), msgTargetInvalid) != 1 {
		t.Fatalf("stdout %q", r.log.text())
	}
	// The same over-long line with "public" as its first 4,096 bytes.
	r2 := typedRig(t, strings.Repeat(" ", 4090)+"public"+"x\nprivate\n")
	if got, _, ok := askTarget(context.Background(), r2.p, r2.stderr); !ok || got != plan.Private {
		t.Fatalf("got %v, %v", got, ok)
	}
}

func TestAskTargetCancels(t *testing.T) {
	cases := []struct{ name, in string }{
		{"empty line", "\n"}, {"empty CRLF", "\r\n"}, {"only white space", "   \n"},
		{"end of input", ""}, {"a partial line then end of input", "public"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := typedRig(t, c.in)
			got, code, ok := askTarget(context.Background(), r.p, r.stderr)
			if ok || got != 0 || code != ExitCancelled {
				t.Fatalf("got %v, %d, %v; want a cancel with exit 4", got, code, ok)
			}
			if r.stderr.String() != cancelLine+"\n" {
				t.Fatalf("stderr %q", r.stderr)
			}
			if strings.Contains(r.log.text(), msgTargetInvalid) {
				t.Fatal("a cancel must not show the re-ask message")
			}
			// A-2: one discard before the prompt and one at the ending.
			if r.log.discards() != 2 {
				t.Fatalf("%d discards, want 2", r.log.discards())
			}
		})
	}
}

func TestAskTargetSignal(t *testing.T) { // AC-13: at the target prompt
	t.Run("while waiting", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		type res struct {
			code int
			ok   bool
		}
		done := make(chan res, 1)
		go func() {
			_, code, ok := askTarget(ctx, r.p, r.stderr)
			done <- res{code, ok}
		}()
		r.in.waitBlocked(t)
		cancel()
		if got := <-done; got.ok || got.code != ExitCancelled {
			t.Fatalf("got %+v, want a cancel with exit 4", got)
		}
		if r.stderr.String() != cancelLine+"\n" {
			t.Fatalf("stderr %q", r.stderr)
		}
	})
	t.Run("before the prompt", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, code, ok := askTarget(ctx, r.p, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
		if strings.Contains(r.log.text(), promptTarget) {
			t.Fatal("the prompt was written with a done context")
		}
	})
	t.Run("with a valid answer", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx := newArmedCtx()
		r.in.onNewline = ctx.arm
		r.in.feed("public\n")
		if got, code, ok := askTarget(ctx, r.p, r.stderr); ok || code != ExitCancelled || got != 0 {
			t.Fatalf("got %v, %d, %v; a signal that arrived with the answer cancels", got, code, ok)
		}
	})
}

func TestAskTargetReadFailureIsExit1(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.readErr = errors.New("SENTINEL-READ-ERROR")
	_, code, ok := askTarget(context.Background(), r.p, r.stderr)
	if ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
	want := "repops visibility: " + msgVisibilityTerminalFail + "\nrepops visibility: " + msgSelectTerminalTodo + "\n"
	if r.stderr.String() != want {
		t.Fatalf("stderr %q", r.stderr)
	}
}

func TestAskTargetPromptWriteFailureIsExit1(t *testing.T) {
	r := newPromptRig(t, true)
	r.p.out = failWriter{}
	if _, code, ok := askTarget(context.Background(), r.p, r.stderr); ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
}

// The re-ask message itself cannot be written: exit 1, not an endless loop.
func TestAskTargetMessageWriteFailureIsExit1(t *testing.T) {
	r := typedRig(t, "publik\npublic\n")
	n := 0
	r.log.afterWrite = nil
	r.p.out = writerFunc(func(p []byte) (int, error) {
		n++
		if n == 2 { // the prompt is the first write, the message the second
			return 0, errors.New("write failed")
		}
		return r.log.Write(p)
	})
	if _, code, ok := askTarget(context.Background(), r.p, r.stderr); ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// --- the confirmation prompt (AC-08, AC-09, AC-11) ---------------------------

// threeOfFive is 5 selected, 3 eligible for public: r001..r003 private, one
// already public, one fork.
func threeOfFive() plan.Preview {
	return previewOf(plan.Public, append(privateRepos(3), snap(10, "pub", "PUBLIC", false, false),
		snap(11, "frk", "PRIVATE", true, false))...)
}

// twoOfFour is for private: two public eligible, one already private, one fork.
func twoOfFour() plan.Preview {
	return previewOf(plan.Private, snap(1, "a", "PUBLIC", false, false), snap(2, "b", "PUBLIC", false, false),
		snap(3, "c", "PRIVATE", false, false), snap(4, "d", "PUBLIC", true, false))
}

func checkConfirmation(t *testing.T, pv plan.Preview, in string, accept bool) {
	t.Helper()
	r := typedRig(t, in)
	conf, code, ok := askConfirmation(context.Background(), r.p, pv, r.stderr)
	if accept {
		if !ok || code != ExitSuccess {
			t.Fatalf("%q: got %d, %v; want the run to proceed", in, code, ok)
		}
		if conf.Operation() != pv.Operation() || len(conf.Items()) != len(pv.Items()) {
			t.Fatalf("%q: the confirmed set is not the previewed one", in)
		}
		if r.stderr.Len() != 0 {
			t.Fatalf("stderr %q on an accepted answer", r.stderr)
		}
		return
	}
	if ok || code != ExitCancelled {
		t.Fatalf("%q: got %d, %v; want a cancel with exit 4", in, code, ok)
	}
	if len(conf.Items()) != 0 || conf.Operation() != (plan.Operation{}) {
		t.Fatalf("%q: a cancelled run returned a confirmed set", in)
	}
	if r.stderr.String() != cancelLine+"\n" {
		t.Fatalf("%q: stderr %q", in, r.stderr)
	}
	// Not prompted again, nothing else written (BR-04).
	prompts := 0
	for _, e := range r.log.snapshot() {
		if e == "W:"+confirmPrompt(pv) {
			prompts++
		} else if strings.HasPrefix(e, "W:") {
			t.Fatalf("%q: unexpected output %q", in, e)
		}
	}
	if prompts != 1 {
		t.Fatalf("%q: the prompt was written %d times", in, prompts)
	}
}

func TestConfirmationForPublicAcceptsTheEligibleCount(t *testing.T) { // AC-08
	pv := threeOfFive()
	if !strings.Contains(confirmPrompt(pv), "3") {
		t.Fatal("the prompt does not name 3")
	}
	for _, in := range []string{"3\n", " 3 \n", "3\r\n", hNBSP + "3" + hNBSP + "\n", "\t3\t\n"} {
		checkConfirmation(t, pv, in, true)
	}
	arabic, fullwidth := string(rune(0x663)), string(rune(0xff13))
	for _, in := range []string{"2\n", "5\n", "yes\n", "y\n", "03\n", "+3\n", "3.0\n", arabic + "\n", fullwidth + "\n",
		"\n", "\r\n", "", "3", "three\n", "3 3\n", "0x3\n", "3x\n", "\n3\n", "-3\n", "33\n"} {
		checkConfirmation(t, pv, in, false)
	}
}

func TestConfirmationForPrivateAcceptsYesInAnyAsciiCase(t *testing.T) { // AC-09
	pv := twoOfFour()
	for _, in := range []string{"y\n", "Y\n", "yes\n", "YES\n", "Yes\n", "y\r\n", "yEs\r\n"} {
		checkConfirmation(t, pv, in, true)
	}
	longS := "ye" + string(rune(0x17f)) // long s in place of "s"
	cyrU := string(rune(0x443)) + "es"  // Cyrillic u
	for _, in := range []string{"\n", "n\n", "no\n", " y\n", "y \n", "yy\n", "2\n", "ok\n", longS + "\n", cyrU + "\n",
		"ye\n", "yes please\n", "y", "", hNBSP + "y\n", "\ty\n"} {
		checkConfirmation(t, pv, in, false)
	}
}

// AC-11: the line given to Confirm is what the user typed. A trimmed or
// computed line would accept " y" and the selected count; both cancel.
func TestConfirmationGivesTheTypedLineToConfirm(t *testing.T) {
	checkConfirmation(t, twoOfFour(), " y\n", false)
	checkConfirmation(t, twoOfFour(), "y \n", false)
	checkConfirmation(t, threeOfFive(), "5\n", false) // the selected count
	checkConfirmation(t, threeOfFive(), "3\n", true)
}

func TestConfirmationTooLongNeverAnswers(t *testing.T) { // QA-P4-1
	pv := threeOfFive()
	for _, tail := range []string{"x\n", "\n"} {
		in := strings.Repeat(" ", 4095) + "3" + tail
		// 4,095 spaces and "3" are the first 4,096 bytes: Confirm's TrimSpace would accept them.
		checkConfirmation(t, pv, in, false)
	}
	// An exactly 4,096-byte line is not cut by the cap rule: Confirm decides.
	checkConfirmation(t, pv, strings.Repeat(" ", 4094)+"3\n", true)
	checkConfirmation(t, pv, strings.Repeat(" ", 4094)+"2\n", false)
	// A 4,097-byte line is too long, even if it would be accepted after trimming.
	checkConfirmation(t, pv, strings.Repeat(" ", 4095)+"3\n", false)
}

func TestConfirmationSignals(t *testing.T) { // AC-13: at the confirmation prompt
	pv := threeOfFive()
	t.Run("while waiting", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int, 1)
		go func() {
			_, code, _ := askConfirmation(ctx, r.p, pv, r.stderr)
			done <- code
		}()
		r.in.waitBlocked(t)
		cancel()
		if code := <-done; code != ExitCancelled {
			t.Fatalf("exit %d, want 4", code)
		}
		if r.stderr.String() != cancelLine+"\n" {
			t.Fatalf("stderr %q", r.stderr)
		}
	})
	t.Run("before the prompt", func(t *testing.T) {
		r := newPromptRig(t, true)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, code, ok := askConfirmation(ctx, r.p, pv, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v", code, ok)
		}
		if strings.Contains(r.log.text(), confirmPrompt(pv)) {
			t.Fatal("the prompt was written with a done context")
		}
		if reads, _, _ := r.in.stats(); reads != 0 {
			t.Fatalf("%d reads", reads)
		}
	})
	t.Run("with the right answer", func(t *testing.T) {
		// The signal arrives together with an answer that Confirm would accept:
		// the pending-interrupt check comes after the read and before Confirm (S-5).
		r := newPromptRig(t, true)
		ctx := newArmedCtx()
		r.in.onNewline = ctx.arm
		r.in.feed("3\n")
		if _, code, ok := askConfirmation(ctx, r.p, pv, r.stderr); ok || code != ExitCancelled {
			t.Fatalf("got %d, %v; want a cancel", code, ok)
		}
	})
	t.Run("at the end the answer is accepted", func(t *testing.T) {
		// No signal: the same input proceeds, so the case above tests the check.
		r := typedRig(t, "3\n")
		if _, code, ok := askConfirmation(context.Background(), r.p, pv, r.stderr); !ok || code != ExitSuccess {
			t.Fatalf("got %d, %v", code, ok)
		}
	})
}

func TestConfirmationReadFailureIsExit1(t *testing.T) { // §4.6: a read failure is not an end of input
	r := newPromptRig(t, true)
	r.in.readErr = errors.New("SENTINEL-READ-ERROR")
	_, code, ok := askConfirmation(context.Background(), r.p, threeOfFive(), r.stderr)
	if ok || code != ExitFailure {
		t.Fatalf("got %d, %v", code, ok)
	}
	if strings.Contains(r.stderr.String(), "SENTINEL") || !strings.Contains(r.stderr.String(), msgVisibilityTerminalFail) {
		t.Fatalf("stderr %q", r.stderr)
	}
}

// QA-P4-3: a panic in the read goroutine is exit 1 with catalogue text, no
// stack trace and no panic value, nothing started, at both prompts.
func TestPanicInTheReaderAtBothPrompts(t *testing.T) {
	check := func(t *testing.T, r *promptRig, code int, ok bool) {
		t.Helper()
		if ok || code != ExitFailure {
			t.Fatalf("got %d, %v; want exit 1", code, ok)
		}
		all := r.stderr.String() + r.log.text()
		for _, bad := range []string{"SENTINEL", "goroutine", "panic", ".go:"} {
			if strings.Contains(all, bad) {
				t.Fatalf("output shows %q:\n%s", bad, all)
			}
		}
		if !strings.Contains(r.stderr.String(), msgVisibilityTerminalFail) {
			t.Fatalf("stderr %q", r.stderr)
		}
	}
	t.Run("target", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.panicVal = "SENTINEL-PANIC"
		_, code, ok := askTarget(context.Background(), r.p, r.stderr)
		check(t, r, code, ok)
	})
	t.Run("confirmation", func(t *testing.T) {
		r := newPromptRig(t, true)
		r.in.panicVal = "SENTINEL-PANIC"
		_, code, ok := askConfirmation(context.Background(), r.p, threeOfFive(), r.stderr)
		check(t, r, code, ok)
	})
}

// --- preview and confirmation together (steps 8 and 9) --------------------

func TestPreviewIsOneWriteThenDiscardThenThePrompt(t *testing.T) { // QA-P4-15, AC-12
	pv := threeOfFive()
	r := newPromptRig(t, true)
	r.in.feed("3\n")
	conf, code, ok := previewChange(context.Background(), r.p, pv, nil, r.stderr)
	if !ok || code != ExitSuccess || len(conf.Items()) != 5 {
		t.Fatalf("got %d, %v", code, ok)
	}
	got := r.log.snapshot()
	want := []string{"W:" + renderPreview(pv, nil), "D", "W:" + confirmPrompt(pv)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("order %q, want the preview in one write, the discard, the prompt", got)
	}
	if strings.Contains(got[0], confirmPrompt(pv)) {
		t.Fatal("the preview write holds the prompt")
	}
}

func TestPreviewWithNothingEligibleAsksNothing(t *testing.T) { // AC-07, FR-39, BR-21
	cases := map[string][]model.RepoSnapshot{
		"already in the target": {snap(1, "a", "PUBLIC", false, false)},
		"forks":                 {snap(1, "a", "PRIVATE", true, false)},
		"archived":              {snap(1, "a", "PRIVATE", false, true)},
		"mixture":               {snap(1, "a", "PUBLIC", false, false), snap(2, "b", "PRIVATE", true, true)},
	}
	for name, repos := range cases {
		t.Run(name, func(t *testing.T) {
			r := newPromptRig(t, true)
			pv := previewOf(plan.Public, repos...)
			conf, code, ok := previewChange(context.Background(), r.p, pv, nil, r.stderr)
			if ok || code != ExitSuccess || len(conf.Items()) != 0 {
				t.Fatalf("got %d, %v; want exit 0 and nothing confirmed", code, ok)
			}
			// One write (the preview with its one line), then the best-effort discard.
			got := r.log.snapshot()
			if len(got) != 2 || got[0] != "W:"+renderPreview(pv, nil) || got[1] != "D" {
				t.Fatalf("order %q", got)
			}
			if reads, _, _ := r.in.stats(); reads != 0 {
				t.Fatalf("%d reads: no prompt may be read", reads)
			}
			if r.stderr.Len() != 0 {
				t.Fatalf("stderr %q: nothing to report", r.stderr)
			}
		})
	}
}

func TestPreviewWriteFailureIsExit1(t *testing.T) {
	r := newPromptRig(t, true)
	r.p.out = failWriter{}
	_, code, ok := previewChange(context.Background(), r.p, threeOfFive(), nil, r.stderr)
	if ok || code != ExitFailure || !strings.Contains(r.stderr.String(), msgVisibilityTerminalFail) {
		t.Fatalf("got %d, %v, %q", code, ok, r.stderr)
	}
	if reads, _, _ := r.in.stats(); reads != 0 {
		t.Fatalf("%d reads after a failed preview write", reads)
	}
}

// Only the preview write fails: the later writes would work, so the run must
// stop on the preview itself and never show a prompt after a preview that did
// not reach the terminal.
func TestPreviewWriteFailureStopsBeforeThePrompt(t *testing.T) {
	r := newPromptRig(t, true)
	r.in.feed("3\n")
	n := 0
	r.p.out = writerFunc(func(p []byte) (int, error) {
		n++
		if n == 1 {
			return 0, errors.New("write failed")
		}
		return r.log.Write(p)
	})
	_, code, ok := previewChange(context.Background(), r.p, threeOfFive(), nil, r.stderr)
	if ok || code != ExitFailure || n != 1 {
		t.Fatalf("got %d, %v after %d writes", code, ok, n)
	}
	if reads, _, _ := r.in.stats(); reads != 0 {
		t.Fatalf("%d reads", reads)
	}
}

func TestPreviewOfAnUnsetOperationIsAnInternalError(t *testing.T) { // AC-22
	r := newPromptRig(t, true)
	for _, op := range []plan.Operation{{}, plan.ChangeVisibility(0), plan.Delete()} {
		pv := plan.NewPreview(op, privateRepos(2))
		_, code, ok := previewChange(context.Background(), r.p, pv, nil, r.stderr)
		if ok || code != ExitFailure {
			t.Fatalf("operation %v: got %d, %v", op, code, ok)
		}
	}
	if !strings.Contains(r.stderr.String(), crashMessage) || r.log.text() != "" {
		t.Fatalf("stderr %q, stdout %q", r.stderr, r.log.text())
	}
}

// AC-13: a signal during the preview output, between the preview and the
// prompt: no prompt is shown, nothing is read, exit 4.
func TestSignalBetweenThePreviewAndThePrompt(t *testing.T) {
	r := newPromptRig(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	r.log.afterWrite = func(int) { cancel() } // the preview was just written
	r.in.feed("3\n")
	pv := threeOfFive()
	_, code, ok := previewChange(ctx, r.p, pv, nil, r.stderr)
	if ok || code != ExitCancelled {
		t.Fatalf("got %d, %v", code, ok)
	}
	if strings.Contains(r.log.text(), confirmPrompt(pv)) {
		t.Fatal("the prompt was shown after the signal")
	}
	if reads, _, _ := r.in.stats(); reads != 0 {
		t.Fatalf("%d reads", reads)
	}
	if r.stderr.String() != cancelLine+"\n" {
		t.Fatalf("stderr %q", r.stderr)
	}
}

func TestPreviewRedactsTheSessionSecrets(t *testing.T) { // AC-21, Q-2
	r := newPromptRig(t, true)
	r.in.feed("3\n")
	repos := privateRepos(3)
	repos[1].Name = "x-SESSIONSECRET-y"
	if _, _, ok := previewChange(context.Background(), r.p, previewOf(plan.Public, repos...), []string{"SESSIONSECRET"}, r.stderr); !ok {
		t.Fatal("not confirmed")
	}
	if strings.Contains(r.log.text(), "SESSIONSECRET") || !strings.Contains(r.log.text(), "[REDACTED]") {
		t.Fatalf("output:\n%s", r.log.text())
	}
}
