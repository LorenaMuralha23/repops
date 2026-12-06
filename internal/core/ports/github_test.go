package ports

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/text"
)

func TestGatewayErrorsAreDistinct(t *testing.T) {
	errs := []error{ErrDenied, ErrExpired, ErrRejected, &NetworkError{Step: StepPoll},
		&RateLimitError{Step: StepValidation}, &UnexpectedError{Step: StepDeviceCode},
		ErrNotFound, ErrUnreadable, ErrAccessRefused, ErrWriteFailed, ErrDeleteFailed}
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
}

func TestGatewayErrorTextNamesTheStep(t *testing.T) { // S-7
	steps := map[Step]string{
		StepDeviceCode: "device code request",
		StepPoll:       "authorization check",
		StepRefresh:    "credential refresh",
		StepValidation: "credential validation",
	}
	for step, name := range steps {
		for _, err := range []error{&NetworkError{Step: step}, &RateLimitError{Step: step},
			&UnexpectedError{Step: step, Status: 502}} {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("%T for step %d = %q, want it to name %q", err, step, err.Error(), name)
			}
		}
	}
}

func TestGatewayErrorDetails(t *testing.T) {
	reset := time.Date(2026, 12, 6, 15, 4, 5, 0, time.UTC)
	cases := []struct {
		err  error
		want []string
	}{
		{&NetworkError{Step: StepPoll, Timeout: true}, []string{"network error", "timed out"}},
		{&RateLimitError{Step: StepValidation, ResetAt: reset}, []string{"rate limit", "2026-12-06T15:04:05Z"}},
		{&RateLimitError{Step: StepPoll, Secondary: true, RetryAfter: 60 * time.Second}, []string{"secondary rate limit", "1m0s"}},
		{&UnexpectedError{Step: StepPoll, Status: 503, Detail: text.Sanitize("x")}, []string{"server error", "HTTP 503", ": x"}},
		{&UnexpectedError{Step: StepPoll, Status: 307}, []string{"unexpected GitHub response", "HTTP 307"}},
		{&UnexpectedError{Step: StepDeviceCode, Detail: text.Sanitize("bad\x1b[2J")}, []string{`bad\x1b[2J`}},
	}
	for _, tc := range cases {
		got := tc.err.Error()
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%q lacks %q", got, want)
			}
		}
		if strings.ContainsAny(got, "\x1b\r\n") {
			t.Errorf("%q contains a control character", got)
		}
	}
	u := &UnexpectedError{Status: 503}
	if !u.ServerError() || u.Redirect() {
		t.Error("503 classification wrong")
	}
	u = &UnexpectedError{Status: 307}
	if u.ServerError() || !u.Redirect() {
		t.Error("307 classification wrong")
	}
	var target *RateLimitError
	if !errors.As(fmt.Errorf("wrapped: %w", &RateLimitError{Step: StepPoll}), &target) {
		t.Error("RateLimitError does not unwrap")
	}
}

func TestGatewayValuesNeverFormatSecrets(t *testing.T) {
	dc := DeviceCode{DeviceCode: NewSecret(sentinelAccess), UserCode: text.Sanitize("ABCD-1234")}
	ts := TokenSet{Access: NewSecret(sentinelAccess), Refresh: NewSecret(sentinelRefresh)}
	pr := PollResult{Status: PollGranted, Tokens: ts}
	for _, v := range []any{dc, ts, pr, &dc, &ts, &pr} {
		for _, verb := range []string{"%v", "%+v", "%#v"} {
			assertNoSentinel(t, verb, fmt.Sprintf(verb, v))
		}
	}
	if PollGranted.String() != "PollGranted" || PollStatus(9).String() != "PollStatus(9)" {
		t.Error("PollStatus.String is wrong")
	}
}
