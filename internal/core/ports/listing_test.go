package ports

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

func TestListingStepIsNamed(t *testing.T) {
	for _, err := range []error{&NetworkError{Step: StepListing}, &RateLimitError{Step: StepListing},
		&UnexpectedError{Step: StepListing, Status: 502}, &ForbiddenError{Step: StepListing}} {
		if !strings.Contains(err.Error(), "repository listing") {
			t.Errorf("%T = %q, want it to name the repository listing", err, err.Error())
		}
	}
}

func TestForbiddenError(t *testing.T) {
	plain := &ForbiddenError{Step: StepListing, Detail: text.Sanitize("Resource\x1b[2J protected")}
	if got := plain.Error(); !strings.Contains(got, "HTTP 403") || !strings.Contains(got, `Resource\x1b[2J protected`) ||
		strings.Contains(got, "single sign-on") || strings.ContainsAny(got, "\x1b\r\n") {
		t.Errorf("plain 403 text = %q", got)
	}
	sso := &ForbiddenError{Step: StepListing, SSO: true}
	if got := sso.Error(); !strings.Contains(got, "single sign-on authorization required") {
		t.Errorf("SSO 403 text = %q", got)
	}
	var target *ForbiddenError
	if !errors.As(fmt.Errorf("wrapped: %w", sso), &target) || !target.SSO {
		t.Error("ForbiddenError does not unwrap")
	}
	for _, other := range []error{ErrRejected, &UnexpectedError{Status: 403}, &RateLimitError{}} {
		if errors.As(other, &target) {
			t.Errorf("%T matched *ForbiddenError", other)
		}
	}
}

func TestEntryKindString(t *testing.T) {
	want := map[EntryKind]string{EntryFile: "EntryFile", EntryDir: "EntryDir", EntrySubmodule: "EntrySubmodule",
		EntryOther: "EntryOther", EntryKind(9): "EntryKind(9)"}
	for k, s := range want {
		if k.String() != s {
			t.Errorf("%d.String() = %q, want %q", int(k), k.String(), s)
		}
	}
}

func TestListPageSize(t *testing.T) { // D-048 (plan D-6); AC-01, AC-33 assume 100
	if ListPageSize != 100 {
		t.Fatalf("ListPageSize = %d, want 100", ListPageSize)
	}
}
