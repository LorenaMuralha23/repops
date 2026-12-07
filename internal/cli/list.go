package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/auth"
	"github.com/LorenaMuralha23/repops/internal/core/listing"
	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Messages of "repops list" (UC-02 spec §6). Kept together for the AC-28
// review. Guard messages are UC-01's, unchanged (access.go). Every listing
// failure prints three lines on stderr: what failed, msgNoList, and what to
// do (S-3).
const (
	msgNoRepositories = "no repositories found"
	msgNoList         = "No list is shown because it would be incomplete."
	msgTryLater       = "Try again later."
	msgListConnect    = `Run "repops login" to connect again, then try again.`
	msgListAborted    = "Interrupted before the listing was complete."
	msgListUnexpected = "unexpected response from GitHub"
)

// runList implements "repops list" (UC-02 §4): guard (FR-03) → "repo" check
// (S-2) → every page (FR-05, FR-40) → render. Nothing is written to stdout
// unless the listing is complete. Every failure, an interrupt included
// (D-046), exits ExitFailure.
func runList(ctx context.Context, deps Deps, stdout, stderr io.Writer) int {
	s, err := requireConnection(ctx, deps, "list", stderr)
	if err != nil {
		return ExitFailure
	}
	if _, ok := checkPermission(s, auth.OpList, "list", stderr); !ok {
		return ExitFailure
	}
	repos, err := listing.ListOwned(ctx, deps.Gateway, s)
	if err != nil {
		printFailure(stderr, "list", listFailure(err))
		return ExitFailure
	}
	loc := deps.Location
	if loc == nil {
		loc = time.Local
	}
	// Rendered in memory first, so a failure while rendering cannot leave a
	// partial list on stdout.
	io.WriteString(stdout, renderList(repos, loc))
	return ExitSuccess
}

// listFailure turns a ListOwned error into the three message lines. Only
// catalogue text, RepOps-built error text and SafeText are printed; an
// unknown error's text is never shown.
func listFailure(err error) []string {
	var (
		rateLimit  *ports.RateLimitError
		network    *ports.NetworkError
		restricted *auth.AccessRestrictedError
		unexpected *ports.UnexpectedError
		anomaly    *listing.AnomalyError
	)
	reason, todo := msgListUnexpected+" during the "+ports.StepListing.String()+".", msgTryLater
	switch {
	case errors.Is(err, auth.ErrInterrupted):
		reason, todo = msgListAborted, msgRunAgain
	case errors.As(err, &rateLimit):
		reason, todo = rateLimit.Error()+".", msgAfterReset
	case errors.Is(err, ports.ErrRejected):
		reason, todo = msgGuardRejected, msgListConnect
	case errors.Is(err, auth.ErrPermissionRemoved):
		reason, todo = auth.ErrPermissionRemoved.Error()+".", msgListConnect
	case errors.As(err, &restricted):
		reason, todo = restricted.Error()+".", msgCheckAccess
	case errors.As(err, &network):
		reason, todo = network.Error()+".", msgCheckNetwork
	case errors.As(err, &anomaly):
		reason = anomaly.Error() + "."
	case errors.As(err, &unexpected):
		reason = unexpectedReason(unexpected)
	}
	return []string{reason, msgNoList, todo}
}

// unexpectedReason words a *ports.UnexpectedError as spec §4.5 row 5/7:
// "unexpected response from GitHub", whatever the status (5xx included).
func unexpectedReason(e *ports.UnexpectedError) string {
	msg := msgListUnexpected + " during the " + e.Step.String()
	if e.Status != 0 {
		msg += " (HTTP " + strconv.Itoa(e.Status) + ")"
	}
	if !e.Detail.IsEmpty() {
		msg += ": " + e.Detail.String()
	}
	return msg + "."
}

// renderList is the D-048 layout (P-1). Layout rule, relied on by tests
// (AC-10): one entry per line; the entries are the lines before the first
// empty line; the last line is the total. An empty account prints only
// msgNoRepositories (FR-08, S-9).
//
// Columns are aligned with text/tabwriter. Every GitHub string is SafeText,
// which holds no TAB, LF, CR, vertical tab, form feed or other control or
// format rune, and valid UTF-8 never holds tabwriter's 0xff escape byte, so
// no GitHub data can add a cell or a line. Alignment counts runes: wide
// characters may misalign columns (cosmetic only).
func renderList(repos []model.RepoSnapshot, loc *time.Location) string {
	if len(repos) == 0 {
		return msgNoRepositories + "\n"
	}
	var b bytes.Buffer
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range repos {
		fmt.Fprintf(tw, "%s\t%s\tfork: %s\tarchived: %s\tREADME: %s\t%s\t%s\n",
			text.Sanitize(r.Name), visibility(r.Visibility), yesNo(r.IsFork), yesNo(r.IsArchived),
			yesNo(r.HasReadme), pushed(r.PushedAt, loc), description(r.Description))
	}
	tw.Flush()
	if len(repos) == 1 {
		b.WriteString("\n1 repository\n")
	} else {
		fmt.Fprintf(&b, "\n%d repositories\n", len(repos))
	}
	return b.String()
}

// visibility: "public" / "private"; any other value as GitHub reports it,
// sanitized (spec §4.2).
func visibility(v string) string {
	switch v {
	case "PUBLIC":
		return "public"
	case "PRIVATE":
		return "private"
	default:
		return text.Sanitize(v).String()
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// pushed: the date of the last push in loc, or "never pushed" (FR-06, S-7).
func pushed(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return "never pushed"
	}
	return "pushed " + t.In(loc).Format(time.DateOnly)
}

// description: "no description" when the raw text is blank (S-7: the test
// runs on the raw text); otherwise sanitized and trimmed, never truncated.
func description(raw string) string {
	if text.IsBlank(raw) {
		return "no description"
	}
	return text.Sanitize(raw).TrimSpace().String()
}
