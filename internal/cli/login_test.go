package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	loginNewAccess  = "gho_SENTINELLOGINACCESS0123456789"
	loginNewRefresh = "ghr_SENTINELLOGINREFRESH012345678"
	loginDevice     = "SENTINELLOGINDEVICE0123456"
	verifyURL       = "https://github.com/login/device"
	userCode        = "WDJB-MJHT"
)

var loginSentinels = []string{loginNewAccess, loginNewRefresh, loginDevice, sentinelAccess, sentinelRefresh}

func loginCode() ports.DeviceCode {
	return ports.DeviceCode{
		DeviceCode:      ports.NewSecret(loginDevice),
		UserCode:        text.Sanitize(userCode),
		VerificationURI: text.Sanitize(verifyURL),
		ExpiresIn:       900 * time.Second,
		Interval:        5 * time.Second,
	}
}

// approve scripts a device flow approved on the first poll for login/scopes.
func approve(gw *testfakes.Gateway, login string, scopes ...string) {
	gw.DeviceCodes = append(gw.DeviceCodes, testfakes.DeviceCodeReply{Code: loginCode()})
	gw.Polls = append(gw.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollGranted,
		Tokens: ports.TokenSet{Access: ports.NewSecret(loginNewAccess), Refresh: ports.NewSecret(loginNewRefresh),
			AccessExpiresIn: 8 * time.Hour}}})
	gw.Users = append(gw.Users, testfakes.UserReply{User: ports.User{Login: login, Scopes: scopes}})
}

// execLogin runs "repops login" with fakes. Call it inside a synctest bubble.
func execLogin(t *testing.T, ctx context.Context, store *testfakes.Store, gw ports.GitHubGateway) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(ctx, []string{"login"}, &out, &errOut, Deps{Store: store, Gateway: gw, GOOS: "windows"})
	stdout, stderr = out.String(), errOut.String()
	assertNoLoginSecret(t, stdout+stderr)
	assertNoRawControl(t, stdout+stderr)
	return code, stdout, stderr
}

// AC-29: no secret, raw or base64, in any output.
func assertNoLoginSecret(t *testing.T, output string) {
	t.Helper()
	if strings.Contains(output, "SENTINEL") {
		t.Fatalf("output leaks a secret:\n%s", output)
	}
	for _, s := range loginSentinels {
		if strings.Contains(output, base64.StdEncoding.EncodeToString([]byte(s))) {
			t.Fatalf("output leaks an encoded secret:\n%s", output)
		}
	}
}

// NFR-08: only LF line breaks; no ESC, CR, other controls or format runes.
func assertNoRawControl(t *testing.T, output string) {
	t.Helper()
	for _, r := range output {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			t.Fatalf("output has raw U+%04X:\n%q", r, output)
		}
	}
}

func mustContainInOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	pos := 0
	for _, p := range parts {
		i := strings.Index(s[pos:], p)
		if i < 0 {
			t.Fatalf("%q missing or out of order in:\n%s", p, s)
		}
		pos += i + len(p)
	}
}

func mustContain(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Errorf("%q missing in:\n%s", p, s)
		}
	}
}

func TestLoginFirstConnect(t *testing.T) { // AC-01
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, "octo-user", "repo")
		code, stdout, stderr := execLogin(t, context.Background(), store, gw)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("exit = %d, stderr = %q", code, stderr)
		}
		mustContainInOrder(t, stdout,
			`"repo" permission`, "full access to all", "public and private repositories",
			"list your repositories", "change their visibility",
			"separate", "only the first time you delete one",
			verifyURL, userCode, "Only enter codes that you started yourself in RepOps.",
			"Connected to GitHub as octo-user.")
		for _, prompt := range []string{"[y/N]", "Continue?", "(y/n)"} {
			if strings.Contains(stdout, prompt) {
				t.Errorf("a confirmation prompt appeared: %q", prompt)
			}
		}
		if len(store.Accounts()) != 1 {
			t.Fatalf("entries = %v, want exactly one", store.Accounts())
		}
	})
}

func TestLoginFailures(t *testing.T) { // AC-02, AC-03, AC-04, AC-07, AC-43, AC-44
	cases := []struct {
		name   string
		script func(store *testfakes.Store, gw *testfakes.Gateway)
		want   []string
	}{
		{"denied", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Polls[0] = testfakes.PollReply{Err: ports.ErrDenied}
		}, []string{"authorization was denied on GitHub", "Nothing was saved"}},
		{"code expired on GitHub", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Polls[0] = testfakes.PollReply{Err: ports.ErrExpired}
		}, []string{"code expired", `"repops login"`, "new code"}},
		{"new credential rejected", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Users[0] = testfakes.UserReply{Err: ports.ErrRejected}
		}, []string{"GitHub rejected the credential", "Nothing was saved"}},
		{"no repo scope", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "read:org")
		}, []string{"insufficient permission", `"repo"`, "Nothing was saved"}},
		{"save fails", func(store *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			store.SaveErr = ports.ErrWriteFailed
		}, []string{"could not be saved", "Nothing was stored"}},
		{"redirect on the token endpoint", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Polls[0] = testfakes.PollReply{Err: &ports.UnexpectedError{Step: ports.StepPoll, Status: 307, Detail: text.Sanitize("redirect not followed")}}
		}, []string{"unexpected GitHub response", "HTTP 307", "redirect not followed"}},
		{"server error", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.DeviceCodes = []testfakes.DeviceCodeReply{{Err: &ports.UnexpectedError{Step: ports.StepDeviceCode, Status: 502}}}
		}, []string{"GitHub server error", "HTTP 502"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				tc.script(store, gw)
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitFailure {
					t.Fatalf("exit = %d, want %d", code, ExitFailure)
				}
				mustContain(t, stderr, append([]string{"repops login: "}, tc.want...)...)
				if strings.Contains(stdout, "Connected") {
					t.Fatalf("stdout claims success:\n%s", stdout)
				}
				if len(store.Accounts()) != 0 {
					t.Fatalf("store holds %v, want nothing", store.Accounts())
				}
			})
		})
	}
}

func TestLoginNetworkFailuresNameTheStep(t *testing.T) { // AC-08, S-7
	const hint = "If you already authorized RepOps on GitHub, connect again; no credential was saved."
	cases := []struct {
		name     string
		script   func(gw *testfakes.Gateway)
		step     string
		wantHint bool
	}{
		{"device code", func(gw *testfakes.Gateway) {
			gw.DeviceCodes = []testfakes.DeviceCodeReply{{Err: &ports.NetworkError{Step: ports.StepDeviceCode}}}
		}, "device code request", false},
		{"poll", func(gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Polls[0] = testfakes.PollReply{Err: &ports.NetworkError{Step: ports.StepPoll, Timeout: true}}
		}, "authorization check", true},
		{"validation", func(gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
			gw.Users[0] = testfakes.UserReply{Err: &ports.NetworkError{Step: ports.StepValidation}}
		}, "credential validation", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				tc.script(gw)
				code, _, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitFailure {
					t.Fatalf("exit = %d", code)
				}
				mustContain(t, stderr, "network error", tc.step)
				if strings.Contains(stderr, hint) != tc.wantHint {
					t.Fatalf("hint shown = %v, want %v:\n%s", !tc.wantHint, tc.wantHint, stderr)
				}
				if n := gw.CallCount(testfakes.MethodPollDeviceToken); n > 1 {
					t.Fatalf("polls = %d: a failed poll was re-sent", n)
				}
				if len(store.Accounts()) != 0 {
					t.Fatal("something was stored")
				}
			})
		})
	}
}

func TestLoginRateLimit(t *testing.T) { // AC-51
	reset := time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)
	const hint = "If you already authorized RepOps on GitHub, connect again"
	for _, withReset := range []bool{true, false} {
		rl := func(step ports.Step) *ports.RateLimitError {
			if withReset {
				return &ports.RateLimitError{Step: step, ResetAt: reset}
			}
			return &ports.RateLimitError{Step: step}
		}
		cases := []struct {
			name     string
			script   func(gw *testfakes.Gateway)
			step     string
			wantHint bool
		}{
			{"device code", func(gw *testfakes.Gateway) {
				gw.DeviceCodes = []testfakes.DeviceCodeReply{{Err: rl(ports.StepDeviceCode)}}
			}, "device code request", false},
			{"poll", func(gw *testfakes.Gateway) {
				approve(gw, "L", "repo")
				gw.Polls[0] = testfakes.PollReply{Err: rl(ports.StepPoll)}
			}, "authorization check", true},
			{"validation", func(gw *testfakes.Gateway) {
				approve(gw, "L", "repo")
				gw.Users[0] = testfakes.UserReply{Err: rl(ports.StepValidation)}
			}, "credential validation", true},
		}
		for _, tc := range cases {
			name := tc.name + map[bool]string{true: " with reset", false: " without reset"}[withReset]
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store, gw := testfakes.NewStore(), &testfakes.Gateway{}
					tc.script(gw)
					code, _, stderr := execLogin(t, context.Background(), store, gw)
					if code != ExitFailure {
						t.Fatalf("exit = %d", code)
					}
					mustContain(t, stderr, "rate limit reached", tc.step)
					if strings.Contains(stderr, "2027-01-15T08:00:00Z") != withReset || strings.Contains(stderr, "resets at") != withReset {
						t.Fatalf("reset time shown wrongly (want shown: %v):\n%s", withReset, stderr)
					}
					if strings.Contains(stderr, hint) != tc.wantHint {
						t.Fatalf("hint shown wrongly:\n%s", stderr)
					}
					last := gw.Calls[len(gw.Calls)-1].Method
					if want := map[string]string{"device code": testfakes.MethodRequestDeviceCode, "poll": testfakes.MethodPollDeviceToken,
						"validation": testfakes.MethodGetUser}[tc.name]; last != want {
						t.Fatalf("last request %s, want %s: nothing may follow the rate-limited one", last, want)
					}
					if len(store.Accounts()) != 0 {
						t.Fatal("something was stored")
					}
				})
			})
		}
	}
	t.Run("secondary with retry-after", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			gw := &testfakes.Gateway{}
			approve(gw, "L", "repo")
			gw.Polls[0] = testfakes.PollReply{Err: &ports.RateLimitError{Step: ports.StepPoll, Secondary: true, RetryAfter: time.Minute}}
			_, _, stderr := execLogin(t, context.Background(), testfakes.NewStore(), gw)
			mustContain(t, stderr, "secondary rate limit reached", "retry after 1m0s")
		})
	})
}

func TestLoginAccessRestricted(t *testing.T) { // AC-53, AC-09
	evil := "SSO required\x1b[2J\r\n\U0000202E " + loginNewAccess
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, "L", "repo")
		// The adapter redacts and sanitizes; the fake reproduces its output.
		gw.Users[0] = testfakes.UserReply{Err: &ports.UnexpectedError{Step: ports.StepValidation, Status: 403,
			Detail: text.Sanitize(strings.ReplaceAll(evil, loginNewAccess, ports.Redacted))}}
		code, _, stderr := execLogin(t, context.Background(), store, gw)
		if code != ExitFailure {
			t.Fatalf("exit = %d", code)
		}
		mustContain(t, stderr, "access restricted by GitHub", `SSO required\x1b[2J\r\n`, "Nothing was saved")
		if len(store.Accounts()) != 0 {
			t.Fatal("something was stored")
		}
	})
}

func TestLoginKeychainUnusable(t *testing.T) { // AC-06, AC-40, S-1
	cases := []struct {
		name string
		err  error
		want []string
	}{
		{"unavailable", &ports.UnavailableError{Component: "Linux Secret Service"},
			[]string{"no system keychain is available (Linux Secret Service)", "never stores credentials in files"}},
		{"refused", ports.ErrAccessRefused, []string{"refused access (locked or denied)"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				approve(gw, "L", "repo")
				store.LoadErr = tc.err
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitFailure || stdout != "" {
					t.Fatalf("exit = %d, stdout = %q", code, stdout)
				}
				mustContain(t, stderr, tc.want...)
				if len(gw.Calls) != 0 || store.SaveCalls != 0 {
					t.Fatalf("requests %d, saves %d: nothing may start", len(gw.Calls), store.SaveCalls)
				}
			})
		})
	}
	t.Run("refused at the write", func(t *testing.T) { // P-3: a lock may surface only at the write
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			approve(gw, "L", "repo")
			store.SaveErr = ports.ErrAccessRefused
			code, _, stderr := execLogin(t, context.Background(), store, gw)
			if code != ExitFailure {
				t.Fatalf("exit = %d", code)
			}
			mustContain(t, stderr, "could not be saved", "refused access (locked or denied)")
		})
	})
}

func TestLoginWithStoredEntry(t *testing.T) { // AC-10, AC-11, AC-37, AC-39, AC-41, AC-48, AC-55
	stored := func(login string) ports.Credential {
		return ports.Credential{Login: login, Access: ports.NewSecret(sentinelAccess), Refresh: ports.NewSecret(sentinelRefresh)}
	}
	cases := []struct {
		name      string
		entry     ports.Credential
		script    func(store *testfakes.Store, gw *testfakes.Gateway)
		want      []string
		wantLogin string
		newFlow   bool
	}{
		{"already connected", stored("L"), func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"repo"}}}}
		}, []string{"Already connected to GitHub as L.", `"repops logout"`}, "L", false},
		{"renamed", stored("L"), func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L2", Scopes: []string{"repo"}}}}
		}, []string{"Already connected to GitHub as L2."}, "L2", false},
		{"renamed, re-key fails", stored("L"), func(store *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L2", Scopes: []string{"repo"}}}}
			store.SaveErr = ports.ErrWriteFailed
		}, []string{"Already connected to GitHub as L2."}, "L", false},
		{"rejected, same account", stored("L"), func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
			approve(gw, "L", "repo")
		}, []string{"GitHub rejected the stored credential for L. Connecting again.", "Connected to GitHub as L."}, "L", true},
		{"rejected, other account", stored("L"), func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
			approve(gw, "M", "repo")
		}, []string{"GitHub rejected the stored credential for L.", "Now connected to GitHub as M (was L)."}, "M", true},
		{"lacks repo", stored("L"), func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Users = []testfakes.UserReply{{User: ports.User{Login: "L", Scopes: []string{"gist"}}}}
			approve(gw, "L", "repo")
		}, []string{`The stored credential for L lacks the required "repo" permission. Connecting again.`, "Connected to GitHub as L."}, "L", true},
		{"unreadable", ports.Credential{Login: "L"}, func(_ *testfakes.Store, gw *testfakes.Gateway) {
			approve(gw, "L", "repo")
		}, []string{"The stored credential is unreadable. Connecting again.", "Connected to GitHub as L."}, "L", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, tc.entry)
				tc.script(store, gw)
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitSuccess || stderr != "" {
					t.Fatalf("exit = %d, stderr:\n%s", code, stderr)
				}
				mustContainInOrder(t, stdout, tc.want...)
				if got := gw.CallCount(testfakes.MethodRequestDeviceCode) == 1; got != tc.newFlow {
					t.Fatalf("device flow started = %v, want %v", got, tc.newFlow)
				}
				if tc.newFlow {
					mustContainInOrder(t, stdout, "Connecting again.", "full access", userCode)
				}
				if accounts := store.Accounts(); len(accounts) != 1 {
					t.Fatalf("entries = %v, want exactly one", accounts)
				}
				if c, _ := store.Load(); c.Login != tc.wantLogin {
					t.Fatalf("stored login = %q, want %q", c.Login, tc.wantLogin)
				}
			})
		})
	}
}

func TestLoginStoredValidationFailureKeepsEntry(t *testing.T) { // AC-42, AC-51, AC-53 (existing entry)
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"network", &ports.NetworkError{Step: ports.StepValidation}, "network error during the credential validation"},
		{"rate limit", &ports.RateLimitError{Step: ports.StepValidation, ResetAt: time.Date(2027, 1, 15, 8, 0, 0, 0, time.UTC)}, "rate limit reached"},
		{"403", &ports.UnexpectedError{Step: ports.StepValidation, Status: 403, Detail: text.Sanitize("Resource not accessible")}, "access restricted by GitHub: Resource not accessible"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, sentinelCredential("L"))
				gw.Users = []testfakes.UserReply{{Err: tc.err}}
				approve(gw, "L", "repo")
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitFailure || stdout != "" {
					t.Fatalf("exit = %d, stdout = %q", code, stdout)
				}
				mustContain(t, stderr, tc.want, "stored credential was not changed")
				if strings.Contains(stderr, "If you already authorized") {
					t.Fatalf("the authorization hint does not apply to a stored entry:\n%s", stderr)
				}
				if gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 || store.SaveCalls != 0 {
					t.Fatal("authorization started or the entry was written")
				}
			})
		})
	}
}

func TestLoginSanitizesGitHubText(t *testing.T) { // AC-09, S-17, QA condition on departure 5
	evil := "ev\x1b[2Jil\r\nx\U0000202Ey\x07"
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, evil, "repo")
		dc := loginCode()
		dc.UserCode = text.Sanitize("AB\x1b[31mCD")
		gw.DeviceCodes[0].Code = dc
		code, stdout, _ := execLogin(t, context.Background(), store, gw) // asserts no raw control
		if code != ExitSuccess {
			t.Fatalf("exit = %d", code)
		}
		mustContain(t, stdout, `AB\x1b[31mCD`, "Connected to GitHub as "+text.Sanitize(evil).String()+".")
	})
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, sentinelCredential(evil))
		gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
		approve(gw, "M"+evil, "repo")
		code, stdout, _ := execLogin(t, context.Background(), store, gw)
		if code != ExitSuccess {
			t.Fatalf("exit = %d", code)
		}
		mustContain(t, stdout, "(was "+text.Sanitize(evil).String()+")", "stored credential for "+text.Sanitize(evil).String())
	})
}

func TestLoginInterruptWhileWaiting(t *testing.T) { // AC-33, QA-V06
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		gw.DeviceCodes = []testfakes.DeviceCodeReply{{Code: loginCode()}}
		for range 50 {
			gw.Polls = append(gw.Polls, testfakes.PollReply{Result: ports.PollResult{Status: ports.PollPending}})
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(23*time.Second, cancel) // "Ctrl+C" between polls
		start := time.Now()
		code, stdout, stderr := execLogin(t, ctx, store, gw)
		if code != ExitFailure {
			t.Fatalf("exit = %d, want %d (D-039)", code, ExitFailure)
		}
		if elapsed := time.Since(start); elapsed != 23*time.Second {
			t.Fatalf("ended %v after start, want at the interrupt", elapsed)
		}
		mustContain(t, stdout, "Ctrl+C")
		mustContain(t, stderr, "Interrupted", "Nothing was saved")
		if n := gw.CallCount(testfakes.MethodPollDeviceToken); n != 4 {
			t.Fatalf("polls = %d, want 4 (5, 10, 15, 20 s): none after the interrupt", n)
		}
		if len(store.Accounts()) != 0 {
			t.Fatal("something was stored")
		}
	})
}

func TestLoginInterruptAfterTokenBeforeWrite(t *testing.T) { // AC-34
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, "L", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		gw.OnCall = func(_ context.Context, m string) error {
			if m == testfakes.MethodGetUser {
				cancel()
			}
			return nil
		}
		code, _, stderr := execLogin(t, ctx, store, gw)
		if code != ExitFailure || store.SaveCalls != 0 || len(store.Accounts()) != 0 {
			t.Fatalf("exit = %d, saves = %d, entries = %v", code, store.SaveCalls, store.Accounts())
		}
		mustContain(t, stderr, "Interrupted", "Nothing was saved")
	})
}

func TestLoginInterruptInsideWriteSucceeds(t *testing.T) { // AC-57
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, "L", "repo")
		ctx, cancel := context.WithCancel(context.Background())
		store.OnSave = cancel
		code, stdout, stderr := execLogin(t, ctx, store, gw)
		if code != ExitSuccess || stderr != "" {
			t.Fatalf("exit = %d, stderr = %q", code, stderr)
		}
		mustContain(t, stdout, "Connected to GitHub as L.")
		if c, err := store.Load(); err != nil || c.Access.Reveal() != loginNewAccess {
			t.Fatal("the complete new credential is not stored")
		}
	})
}

// panicGateway panics with a secret in the panic value (AC-29 forced panic).
type panicGateway struct{ testfakes.Gateway }

func (p *panicGateway) GetUser(context.Context, ports.Secret) (ports.User, error) {
	panic("boom " + loginNewAccess)
}

func TestLoginPanicShowsNoSecret(t *testing.T) { // AC-29, ADR-0008 item 3
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &panicGateway{}
		approve(&gw.Gateway, "L", "repo")
		code, _, stderr := execLogin(t, context.Background(), store, gw)
		if code != ExitFailure || !strings.Contains(stderr, crashMessage) {
			t.Fatalf("exit = %d, stderr = %q", code, stderr)
		}
		if len(store.Accounts()) != 0 {
			t.Fatal("something was stored")
		}
	})
}

func TestLoginSaveRawErrorIsGeneric(t *testing.T) { // AC-07, AC-29
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		approve(gw, "L", "repo")
		store.SaveErr = errors.New("raw keychain failure " + loginNewAccess)
		code, _, stderr := execLogin(t, context.Background(), store, gw) // asserts no sentinel
		if code != ExitFailure {
			t.Fatalf("exit = %d", code)
		}
		mustContain(t, stderr, "could not be saved: the system keychain reported an error")
		if strings.Contains(stderr, "raw keychain failure") {
			t.Fatalf("raw error text shown:\n%s", stderr)
		}
	})
}

func TestLoginRefreshesAStoredEntry(t *testing.T) { // QA-V22 at CLI level
	cases := []struct {
		name    string
		script  func(store *testfakes.Store, gw *testfakes.Gateway)
		code    int
		stdout  []string
		stderr  []string
		newFlow bool
	}{
		{"near expiry: refreshed, already connected", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			gw.Users = []testfakes.UserReply{user("L", "repo")}
		}, ExitSuccess, []string{"Already connected to GitHub as L."}, nil, false},
		{"refresh rejected: reconnect", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{{Err: ports.ErrRejected}}
			approve(gw, "L", "repo")
		}, ExitSuccess, []string{"GitHub rejected the stored credential for L. Connecting again.", "Connected to GitHub as L."}, nil, true},
		{"refresh 5xx: continue", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{{Err: &ports.UnexpectedError{Step: ports.StepRefresh, Status: 502}}}
			gw.Users = []testfakes.UserReply{user("L", "repo")}
		}, ExitSuccess, []string{"Already connected to GitHub as L."}, nil, false},
		{"renewed pair not saved", func(s *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			s.SaveErr = ports.ErrAccessRefused
			approve(gw, "L", "repo")
		}, ExitFailure, nil, []string{"renewed credential could not be saved: the system keychain refused access", // AC-60 (D-045)
			"The previously stored credential is no longer valid.", `Run "repops login" to authenticate again.`}, false},
		{"renewed, then validation fails", func(_ *testfakes.Store, gw *testfakes.Gateway) {
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			gw.Users = []testfakes.UserReply{{Err: &ports.NetworkError{Step: ports.StepValidation}}}
		}, ExitFailure, nil, []string{"network error", "Your stored credential was renewed and is otherwise unchanged."}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringEntry("L", 30*time.Minute))
				tc.script(store, gw)
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != tc.code {
					t.Fatalf("exit = %d, want %d; stderr:\n%s", code, tc.code, stderr)
				}
				mustContainInOrder(t, stdout, tc.stdout...)
				mustContain(t, stderr, tc.stderr...)
				if strings.Contains(stdout+stderr, "renew") && tc.code == ExitSuccess {
					t.Fatalf("a successful refresh must be silent (S-9):\n%s", stdout)
				}
				if got := gw.CallCount(testfakes.MethodRequestDeviceCode) == 1; got != tc.newFlow {
					t.Fatalf("device flow started = %v, want %v", got, tc.newFlow)
				}
			})
		})
	}
}

func TestLoginValidationFailsAfterRenewal(t *testing.T) { // AC-61 (D-045)
	t.Run("401: rejected, new device flow", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, expiringEntry("L", 30*time.Minute))
			gw.Refreshes = []testfakes.TokenReply{refreshReply()}
			gw.Users = []testfakes.UserReply{{Err: ports.ErrRejected}}
			approve(gw, "L", "repo")
			code, stdout, stderr := execLogin(t, context.Background(), store, gw)
			if code != ExitSuccess || stderr != "" {
				t.Fatalf("exit = %d, stderr:\n%s", code, stderr)
			}
			mustContainInOrder(t, stdout, "renewed and saved the stored credential for L", "GitHub then rejected it", "Connecting again.",
				userCode, "Connected to GitHub as L.")
			if gw.CallCount(testfakes.MethodRequestDeviceCode) != 1 {
				t.Fatal("no new device flow")
			}
			assertEntry(t, store, "L", loginNewAccess)
		})
	})
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"network", &ports.NetworkError{Step: ports.StepValidation}},
		{"5xx", &ports.UnexpectedError{Step: ports.StepValidation, Status: 502}},
		{"malformed", &ports.UnexpectedError{Step: ports.StepValidation, Status: 200, Detail: text.Sanitize("malformed response body")}},
	} {
		t.Run(tc.name+": could not be confirmed", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, gw := testfakes.NewStore(), &testfakes.Gateway{}
				store.Put(testfakes.StoreAccount, expiringEntry("L", 30*time.Minute))
				gw.Refreshes = []testfakes.TokenReply{refreshReply()}
				gw.Users = []testfakes.UserReply{{Err: tc.err}}
				approve(gw, "L", "repo")
				code, stdout, stderr := execLogin(t, context.Background(), store, gw)
				if code != ExitFailure || stdout != "" {
					t.Fatalf("exit = %d, stdout %q", code, stdout)
				}
				mustContain(t, stderr, "RepOps renewed and saved the stored credential, but the later validation failed",
					"its validity could not be confirmed", "renewed and is otherwise unchanged")
				if strings.Contains(stderr, "not changed") {
					t.Fatalf("says 'not changed' for a renewed entry:\n%s", stderr)
				}
				if gw.CallCount(testfakes.MethodRequestDeviceCode) != 0 {
					t.Fatal("authorization started")
				}
				assertEntry(t, store, "L", accessRefreshedAccess)
			})
		})
	}
}

func TestLoginInterruptAfterRefreshSave(t *testing.T) { // QA-V27 (C07)
	synctest.Test(t, func(t *testing.T) {
		store, gw := testfakes.NewStore(), &testfakes.Gateway{}
		store.Put(testfakes.StoreAccount, expiringEntry("L", 30*time.Minute))
		gw.Refreshes = []testfakes.TokenReply{refreshReply()}
		gw.Users = []testfakes.UserReply{user("L", "repo")}
		ctx, cancel := context.WithCancel(context.Background())
		store.OnSave = cancel
		code, _, stderr := execLogin(t, ctx, store, gw)
		if code != ExitFailure {
			t.Fatalf("exit = %d", code)
		}
		mustContain(t, stderr, "Interrupted. Your stored credential was renewed and is otherwise unchanged.")
		if gw.CallCount(testfakes.MethodGetUser) != 0 {
			t.Fatal("GET /user was sent after the interrupt")
		}
		assertEntry(t, store, "L", accessRefreshedAccess)
	})
}

func TestLoginMessageWordingPass(t *testing.T) { // QA-V20 (spec §6)
	t.Run("interrupt while validating a stored entry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			store, gw := testfakes.NewStore(), &testfakes.Gateway{}
			store.Put(testfakes.StoreAccount, sentinelCredential("L"))
			gw.Users = []testfakes.UserReply{user("L", "repo")}
			ctx, cancel := context.WithCancel(context.Background())
			gw.OnCall = func(ctx context.Context, _ string) error { cancel(); return ctx.Err() }
			code, _, stderr := execLogin(t, ctx, store, gw)
			if code != ExitFailure {
				t.Fatalf("exit = %d", code)
			}
			mustContain(t, stderr, "Interrupted. Your stored credential was not changed.")
			if strings.Contains(stderr, "Nothing was saved") {
				t.Fatalf("stderr says nothing was saved for a kept entry:\n%s", stderr)
			}
		})
	})
	for _, step := range []string{"poll", "validation"} {
		for _, kind := range []string{"network", "rate limit"} {
			t.Run(kind+" at "+step+" says 'not saved' once", func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store, gw := testfakes.NewStore(), &testfakes.Gateway{}
					approve(gw, "L", "repo")
					var err error = &ports.NetworkError{Step: ports.StepPoll}
					if kind == "rate limit" {
						err = &ports.RateLimitError{Step: ports.StepPoll}
					}
					if step == "poll" {
						gw.Polls[0] = testfakes.PollReply{Err: err}
					} else {
						gw.Users[0] = testfakes.UserReply{Err: err}
					}
					_, _, stderr := execLogin(t, context.Background(), store, gw)
					if strings.Count(strings.ToLower(stderr), "saved") != 1 || strings.Contains(stderr, "Nothing was saved") {
						t.Fatalf("the 'nothing saved' statement must appear once, in the hint:\n%s", stderr)
					}
					mustContain(t, stderr, "If you already authorized RepOps on GitHub, connect again; no credential was saved.")
				})
			})
		}
	}
	t.Run("every failure line ends with what to do", func(t *testing.T) { // AC-30 spot check
		synctest.Test(t, func(t *testing.T) {
			gw := &testfakes.Gateway{}
			gw.DeviceCodes = []testfakes.DeviceCodeReply{{Err: &ports.NetworkError{Step: ports.StepDeviceCode}}}
			_, _, stderr := execLogin(t, context.Background(), testfakes.NewStore(), gw)
			mustContain(t, stderr, "network error during the device code request. Nothing was saved.", `Run "repops login" to try again.`)
		})
	})
}
