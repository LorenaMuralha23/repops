// Package keychain stores the RepOps credential in the OS keychain through
// github.com/zalando/go-keyring (ADR-0004, D-041): Windows Credential Manager,
// macOS Keychain or a Linux Secret Service. There is no file fallback.
package keychain

import (
	"encoding/json"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// The production entry (D-041): one fixed key; the login is inside the value.
// On Windows it appears as the generic credential "repops:github.com".
const (
	Service = "repops"
	Account = "github.com"
)

// backend is the subset of go-keyring the adapter uses. It exists so unit
// tests can count calls and inject errors without touching the real keychain.
type backend interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	DeleteAll(service string) error
}

type goKeyring struct{}

func (goKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (goKeyring) Set(service, user, value string) error    { return keyring.Set(service, user, value) }
func (goKeyring) DeleteAll(service string) error           { return keyring.DeleteAll(service) }

// Store is the OS keychain implementation of ports.CredentialStore.
type Store struct {
	service string
	be      backend
	goos    string
}

var _ ports.CredentialStore = (*Store)(nil)

// New returns a store for the given keychain service. Production uses
// Service; tests use a unique "repops-test-*" service so they can never touch
// the real entry. An empty service is refused because DeleteAll would be unsafe.
func New(service string) (*Store, error) {
	if service == "" {
		return nil, errors.New("keychain: empty service name")
	}
	return newWithBackend(service, goKeyring{}, runtime.GOOS), nil
}

func newWithBackend(service string, be backend, goos string) *Store {
	return &Store{service: service, be: be, goos: goos}
}

// wire is the keychain value. It is the only place where secrets are
// serialized in clear, and it is only ever handed to the OS keychain.
type wire struct {
	Login           string    `json:"login"`
	AccessToken     string    `json:"access_token"`
	RefreshToken    string    `json:"refresh_token,omitempty"`
	AccessExpiresAt time.Time `json:"access_expires_at,omitzero"`
}

// Load reads the entry. Unreadable means only: not parseable, or no access
// token (S-4 as corrected by QA-S17).
func (s *Store) Load() (ports.Credential, error) {
	value, err := s.be.Get(s.service, Account)
	if errors.Is(err, keyring.ErrNotFound) {
		return ports.Credential{}, ports.ErrNotFound
	}
	if err != nil {
		return ports.Credential{}, s.classify(err, ports.ErrAccessRefused)
	}
	var w wire
	// The JSON error is dropped on purpose: its text can quote the value.
	if json.Unmarshal([]byte(value), &w) != nil || w.AccessToken == "" {
		return ports.Credential{}, ports.ErrUnreadable
	}
	return ports.Credential{
		Login:           w.Login,
		Access:          ports.NewSecret(w.AccessToken),
		Refresh:         ports.NewSecret(w.RefreshToken),
		AccessExpiresAt: w.AccessExpiresAt,
	}, nil
}

// Save writes the complete value with exactly one call (AC-50). Replacing is
// done by the keychain itself (WinCred write, macOS -U, Secret Service
// replace=true); whether that call is atomic is the OS keychain's property.
func (s *Store) Save(c ports.Credential) error {
	value, err := json.Marshal(wire{
		Login:           c.Login,
		AccessToken:     c.Access.Reveal(),
		RefreshToken:    c.Refresh.Reveal(),
		AccessExpiresAt: c.AccessExpiresAt,
	})
	if err != nil {
		return ports.ErrWriteFailed
	}
	if err := s.be.Set(s.service, Account, string(value)); err != nil {
		return s.classify(err, ports.ErrWriteFailed)
	}
	return nil
}

// DeleteAll removes every entry under the service, for any account (AC-38).
func (s *Store) DeleteAll() error {
	err := s.be.DeleteAll(s.service)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return s.classify(err, ports.ErrDeleteFailed)
}

// classify maps a go-keyring error to a port error. The raw error is never
// returned: it is not shown to users and may contain keychain details.
// Recognized signatures come from the go-keyring v0.2.8 and godbus v5.2.2
// sources; only the Windows backend has been observed at runtime (D-025).
// Anything unrecognized falls back to the operation's own failure (fail closed).
func (s *Store) classify(err error, fallback error) error {
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return &ports.UnavailableError{Component: s.component()}
	}
	if errors.Is(err, keyring.ErrSetDataTooBig) {
		return ports.ErrWriteFailed
	}
	msg := err.Error()
	switch s.goos {
	case "windows":
		var errno syscall.Errno
		if errors.As(err, &errno) {
			switch errno {
			case 1312: // ERROR_NO_SUCH_LOGON_SESSION: no Credential Manager for this session
				return &ports.UnavailableError{Component: s.component()}
			case 5: // ERROR_ACCESS_DENIED
				return ports.ErrAccessRefused
			}
		}
	case "darwin":
		if errors.Is(err, exec.ErrNotFound) {
			return &ports.UnavailableError{Component: s.component()}
		}
	default: // Linux and the BSDs: D-Bus Secret Service
		if strings.Contains(msg, "org.freedesktop.Secret.Error.IsLocked") ||
			strings.Contains(msg, "failed to unlock") {
			return ports.ErrAccessRefused
		}
		if errors.Is(err, exec.ErrNotFound) || // dbus-launch missing
			errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENOENT) ||
			strings.Contains(msg, "couldn't determine address of session bus") ||
			strings.Contains(msg, "invalid bus address") ||
			strings.Contains(msg, "org.freedesktop.secrets") ||
			strings.Contains(msg, "org.freedesktop.DBus.Error.ServiceUnknown") {
			return &ports.UnavailableError{Component: s.component()}
		}
	}
	return fallback
}

// component names the keychain RepOps needs on this OS (spec §4.3).
func (s *Store) component() string {
	switch s.goos {
	case "windows":
		return "Windows Credential Manager"
	case "darwin":
		return "macOS Keychain"
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly":
		return "a Secret Service provider such as GNOME Keyring or KWallet"
	default:
		return "a supported system keychain"
	}
}
