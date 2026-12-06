package keychain

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/testfakes"
)

const (
	sentinelAccess  = "gho_SENTINELACCESS0123456789abcdef"
	sentinelRefresh = "ghr_SENTINELREFRESH0123456789abcdef"
	testService     = "repops-test-unit"
)

// memBackend is an in-memory stand-in for go-keyring that records every call.
type memBackend struct {
	values map[[2]string]string
	calls  []string

	getErr, setErr, deleteErr error
}

func newMem() *memBackend { return &memBackend{values: map[[2]string]string{}} }

func (m *memBackend) Get(service, user string) (string, error) {
	m.calls = append(m.calls, "Get "+service+" "+user)
	if m.getErr != nil {
		return "", m.getErr
	}
	v, ok := m.values[[2]string{service, user}]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memBackend) Set(service, user, value string) error {
	m.calls = append(m.calls, "Set "+service+" "+user)
	if m.setErr != nil {
		return m.setErr
	}
	m.values[[2]string{service, user}] = value
	return nil
}

func (m *memBackend) DeleteAll(service string) error {
	m.calls = append(m.calls, "DeleteAll "+service)
	if m.deleteErr != nil {
		return m.deleteErr
	}
	for k := range m.values {
		if k[0] == service {
			delete(m.values, k)
		}
	}
	return nil
}

func sentinelCredential() ports.Credential {
	return ports.Credential{
		Login:           "octo-user",
		Access:          ports.NewSecret(sentinelAccess),
		Refresh:         ports.NewSecret(sentinelRefresh),
		AccessExpiresAt: time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC),
	}
}

func assertNoSentinel(t *testing.T, label, s string) {
	t.Helper()
	if strings.Contains(s, "SENTINEL") {
		t.Errorf("%s leaks a secret: %q", label, s)
	}
}

func TestNewRejectsEmptyService(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("New(\"\") must fail: an empty service would make DeleteAll unsafe")
	}
	s, err := New(testService)
	if err != nil || s == nil {
		t.Fatalf("New(%q) = %v, %v", testService, s, err)
	}
}

func TestProductionKeyIsFixed(t *testing.T) {
	if Service != "repops" || Account != "github.com" {
		t.Fatalf("production key = %q/%q, want repops/github.com (D-041)", Service, Account)
	}
}

func TestAdapterContractWithMemoryBackend(t *testing.T) {
	testfakes.StoreContract(t, func(*testing.T) ports.CredentialStore {
		return newWithBackend(testService, newMem(), "windows")
	})
}

// AC-50: every save is one write call of one complete value, at the fixed key.
func TestSaveIsOneWriteOfTheCompleteValue(t *testing.T) {
	m := newMem()
	s := newWithBackend(testService, m, "windows")
	if err := s.Save(sentinelCredential()); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 1 || m.calls[0] != "Set "+testService+" "+Account {
		t.Fatalf("calls = %v, want exactly one Set at the fixed account", m.calls)
	}
	var wire map[string]any
	if err := json.Unmarshal([]byte(m.values[[2]string{testService, Account}]), &wire); err != nil {
		t.Fatalf("stored value is not JSON: %v", err)
	}
	for _, key := range []string{"login", "access_token", "refresh_token", "access_expires_at"} {
		if _, ok := wire[key]; !ok {
			t.Errorf("stored value has no %q field", key)
		}
	}
	if wire["login"] != "octo-user" {
		t.Errorf("login in value = %v", wire["login"])
	}
}

func TestSaveOmitsAbsentRefreshData(t *testing.T) {
	m := newMem()
	s := newWithBackend(testService, m, "windows")
	if err := s.Save(ports.Credential{Login: "u", Access: ports.NewSecret("gho_x")}); err != nil {
		t.Fatal(err)
	}
	v := m.values[[2]string{testService, Account}]
	for _, key := range []string{"refresh_token", "access_expires_at"} {
		if strings.Contains(v, key) {
			t.Errorf("value contains %q although it is absent: keys only expected when present", key)
		}
	}
}

// S-4 as corrected (QA-S17): unreadable = unparseable or no access token; nothing else.
func TestLoadUnreadable(t *testing.T) {
	cases := map[string]string{
		"not JSON":                "garbage " + sentinelAccess,
		"truncated JSON":          `{"access_token":"` + sentinelAccess,
		"empty object":            `{}`,
		"no access token":         `{"login":"octo-user","refresh_token":"` + sentinelRefresh + `"}`,
		"empty access token":      `{"login":"octo-user","access_token":""}`,
		"access token not string": `{"access_token":42}`,
		"JSON array":              `["` + sentinelAccess + `"]`,
		"bad expiry":              `{"access_token":"gho_x","access_expires_at":"yesterday ` + sentinelRefresh + `"}`,
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMem()
			m.values[[2]string{testService, Account}] = value
			_, err := newWithBackend(testService, m, "windows").Load()
			if !errors.Is(err, ports.ErrUnreadable) {
				t.Fatalf("Load() error = %v, want ErrUnreadable", err)
			}
			assertNoSentinel(t, "error", err.Error())
			assertNoSentinel(t, "error %+v", fmt.Sprintf("%+v", err))
		})
	}
}

func TestLoadReadableEdgeCases(t *testing.T) {
	cases := map[string]string{
		"access token only (no refresh, no expiry, no login)": `{"access_token":"gho_x"}`,
		"unknown extra field": `{"access_token":"gho_x","login":"u","future":1}`,
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			m := newMem()
			m.values[[2]string{testService, Account}] = value
			c, err := newWithBackend(testService, m, "windows").Load()
			if err != nil {
				t.Fatalf("Load() error = %v, want a readable entry", err)
			}
			if c.Access.Reveal() != "gho_x" || !c.Refresh.IsEmpty() {
				t.Fatal("decoded credential is wrong")
			}
		})
	}
}

func TestDeleteAllUsesTheServiceOnly(t *testing.T) {
	m := newMem()
	m.values[[2]string{testService, Account}] = `{"access_token":"a"}`
	m.values[[2]string{testService, "octo-user"}] = `{"access_token":"b"}` // stale, AC-38
	m.values[[2]string{"other-app", Account}] = `{"access_token":"c"}`
	s := newWithBackend(testService, m, "windows")
	if err := s.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	if len(m.values) != 1 {
		t.Fatalf("%d entries left, want only the other application's entry", len(m.values))
	}
	if _, ok := m.values[[2]string{"other-app", Account}]; !ok {
		t.Fatal("DeleteAll removed an entry of another service")
	}
}

func TestDeleteAllNotFoundIsNotAnError(t *testing.T) {
	m := newMem()
	m.deleteErr = keyring.ErrNotFound
	if err := newWithBackend(testService, m, "windows").DeleteAll(); err != nil {
		t.Fatalf("DeleteAll() error = %v, want nil", err)
	}
}

type op int

const (
	opLoad op = iota
	opSave
	opDelete
)

func (o op) String() string { return [...]string{"load", "save", "delete"}[o] }

// Classification (plan §4 P-3). Source-derived from go-keyring v0.2.8 and godbus
// v5.2.2; only the Windows backend has been observed at runtime.
func TestErrorClassification(t *testing.T) {
	raw := func(msg string) error { return errors.New(msg + " " + sentinelAccess) }
	unavailable := func(component string) func(t *testing.T, err error) {
		return func(t *testing.T, err error) {
			var u *ports.UnavailableError
			if !errors.As(err, &u) || u.Component != component {
				t.Fatalf("error = %v, want UnavailableError(%q)", err, component)
			}
		}
	}
	is := func(target error) func(t *testing.T, err error) {
		return func(t *testing.T, err error) {
			if !errors.Is(err, target) {
				t.Fatalf("error = %v, want %v", err, target)
			}
		}
	}
	const linuxComponent = "a Secret Service provider such as GNOME Keyring or KWallet"
	cases := []struct {
		name  string
		goos  string
		err   error
		check map[op]func(*testing.T, error)
	}{
		{"unsupported platform", "plan9", keyring.ErrUnsupportedPlatform, map[op]func(*testing.T, error){
			opLoad: unavailable("a supported system keychain"), opSave: unavailable("a supported system keychain"), opDelete: unavailable("a supported system keychain")}},
		{"windows no logon session", "windows", syscall.Errno(1312), map[op]func(*testing.T, error){
			opLoad: unavailable("Windows Credential Manager"), opSave: unavailable("Windows Credential Manager"), opDelete: unavailable("Windows Credential Manager")}},
		{"windows access denied", "windows", syscall.Errno(5), map[op]func(*testing.T, error){
			opLoad: is(ports.ErrAccessRefused), opSave: is(ports.ErrAccessRefused), opDelete: is(ports.ErrAccessRefused)}},
		{"windows other error", "windows", raw("boom"), map[op]func(*testing.T, error){
			opLoad: is(ports.ErrAccessRefused), opSave: is(ports.ErrWriteFailed), opDelete: is(ports.ErrDeleteFailed)}},
		{"value too big", "windows", keyring.ErrSetDataTooBig, map[op]func(*testing.T, error){
			opSave: is(ports.ErrWriteFailed)}},
		{"linux no session bus", "linux", raw("dbus: couldn't determine address of session bus"), map[op]func(*testing.T, error){
			opLoad: unavailable(linuxComponent), opSave: unavailable(linuxComponent), opDelete: unavailable(linuxComponent)}},
		{"linux no secret service", "linux", raw("The name org.freedesktop.secrets was not provided by any .service files"), map[op]func(*testing.T, error){
			opLoad: unavailable(linuxComponent), opSave: unavailable(linuxComponent), opDelete: unavailable(linuxComponent)}},
		{"linux service unknown", "linux", raw("org.freedesktop.DBus.Error.ServiceUnknown"), map[op]func(*testing.T, error){
			opLoad: unavailable(linuxComponent)}},
		{"linux dbus-launch missing", "linux", &exec.Error{Name: "dbus-launch", Err: exec.ErrNotFound}, map[op]func(*testing.T, error){
			opLoad: unavailable(linuxComponent)}},
		{"linux socket refused", "linux", fmt.Errorf("dial: %w", syscall.ECONNREFUSED), map[op]func(*testing.T, error){
			opLoad: unavailable(linuxComponent)}},
		{"linux locked", "linux", raw("org.freedesktop.Secret.Error.IsLocked"), map[op]func(*testing.T, error){
			opLoad: is(ports.ErrAccessRefused), opSave: is(ports.ErrAccessRefused), opDelete: is(ports.ErrAccessRefused)}},
		{"linux unlock refused", "linux", raw("failed to unlock correct collection '/org/freedesktop/secrets/aliases/default'"), map[op]func(*testing.T, error){
			opSave: is(ports.ErrAccessRefused)}},
		{"macos security tool missing", "darwin", &exec.Error{Name: "/usr/bin/security", Err: exec.ErrNotFound}, map[op]func(*testing.T, error){
			opLoad: unavailable("macOS Keychain"), opSave: unavailable("macOS Keychain"), opDelete: unavailable("macOS Keychain")}},
		{"macos tool failure", "darwin", raw("exit status 51"), map[op]func(*testing.T, error){
			opLoad: is(ports.ErrAccessRefused), opSave: is(ports.ErrWriteFailed), opDelete: is(ports.ErrDeleteFailed)}},
	}
	for _, tc := range cases {
		for o, check := range tc.check {
			t.Run(tc.name+"/"+o.String(), func(t *testing.T) {
				m := newMem()
				m.getErr, m.setErr, m.deleteErr = tc.err, tc.err, tc.err
				s := newWithBackend(testService, m, tc.goos)
				var err error
				switch o {
				case opLoad:
					_, err = s.Load()
				case opSave:
					err = s.Save(sentinelCredential())
				case opDelete:
					err = s.DeleteAll()
				}
				check(t, err)
				assertNoSentinel(t, "error", err.Error())
			})
		}
	}
}

func TestSecretsNeverInErrorsOrFormatting(t *testing.T) {
	m := newMem()
	m.setErr = errors.New("write failed for " + sentinelAccess)
	s := newWithBackend(testService, m, "windows")
	err := s.Save(sentinelCredential())
	assertNoSentinel(t, "save error", err.Error())
	assertNoSentinel(t, "store %+v", fmt.Sprintf("%+v", s))
}
