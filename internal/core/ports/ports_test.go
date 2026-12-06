package ports

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	sentinelAccess  = "gho_SENTINELACCESS0123456789abcdef"
	sentinelRefresh = "ghr_SENTINELREFRESH0123456789abcdef"
)

func sentinelCredential() Credential {
	return Credential{
		Login:           "octo-user",
		Access:          NewSecret(sentinelAccess),
		Refresh:         NewSecret(sentinelRefresh),
		AccessExpiresAt: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC),
	}
}

func assertNoSentinel(t *testing.T, label, s string) {
	t.Helper()
	for _, sentinel := range []string{sentinelAccess, sentinelRefresh, "SENTINEL"} {
		if strings.Contains(s, sentinel) {
			t.Errorf("%s leaks a secret: %q", label, s)
		}
	}
}

func TestSecretNeverFormatsItsValue(t *testing.T) {
	s := NewSecret(sentinelAccess)
	verbs := []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%T %v", "%10s", "%-10v"}
	for _, verb := range verbs {
		out := fmt.Sprintf(verb, s)
		assertNoSentinel(t, verb, out)
		if verb != "%T %v" && !strings.Contains(out, Redacted) {
			t.Errorf("%s = %q, want the redacted placeholder", verb, out)
		}
	}
	assertNoSentinel(t, "String", s.String())
	assertNoSentinel(t, "GoString", s.GoString())
	assertNoSentinel(t, "Sprint", fmt.Sprint(s))
	assertNoSentinel(t, "Sprintln", fmt.Sprintln(s))
	assertNoSentinel(t, "Errorf %w-free", fmt.Errorf("token %v", s).Error())
}

func TestSecretNeverMarshalsItsValue(t *testing.T) {
	s := NewSecret(sentinelAccess)
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSentinel(t, "json", string(b))
	text, err := s.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	assertNoSentinel(t, "text", string(text))
}

func TestSecretRevealAndEmpty(t *testing.T) {
	if got := NewSecret(sentinelAccess).Reveal(); got != sentinelAccess {
		t.Fatalf("Reveal() did not return the value")
	}
	if !NewSecret("").IsEmpty() || NewSecret("x").IsEmpty() {
		t.Fatal("IsEmpty is wrong")
	}
	var zero Secret
	if !zero.IsEmpty() {
		t.Fatal("zero Secret must be empty")
	}
}

func TestCredentialNeverFormatsSecrets(t *testing.T) {
	c := sentinelCredential()
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		assertNoSentinel(t, verb, fmt.Sprintf(verb, c))
		assertNoSentinel(t, verb+" pointer", fmt.Sprintf(verb, &c))
	}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	assertNoSentinel(t, "json", string(b))
}

func TestStoreErrorsAreDistinctAndCarryNoSecret(t *testing.T) {
	errs := []error{ErrNotFound, ErrUnreadable, ErrAccessRefused, ErrWriteFailed, ErrDeleteFailed,
		&UnavailableError{Component: "Windows Credential Manager"}}
	for i, a := range errs {
		if a.Error() == "" {
			t.Errorf("error %d has empty text", i)
		}
		for j, b := range errs {
			if i != j && errors.Is(a, b) {
				t.Errorf("error %d matches error %d", i, j)
			}
		}
	}
	var u *UnavailableError
	if !errors.As(fmt.Errorf("wrapped: %w", &UnavailableError{Component: "macOS Keychain"}), &u) ||
		u.Component != "macOS Keychain" {
		t.Fatal("UnavailableError does not unwrap with its component")
	}
}
