// Copied from spikes/poc2-auth-keyring (PoC-2) for self-containment. Throwaway.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	// keyringService is spike-only so nothing collides with the product's
	// future "repops" entry (ADR-0004).
	keyringService = "repops-poc2" // shared with PoC-2 on purpose: phase B reuses that login
	keyringAccount = expectedLogin
)

var ErrNotFound = errors.New("no stored credential")

// Credential is what the spike keeps in the keyring: both tokens and the
// token-response metadata (ADR-0003 item 6, ADR-0004 item 1).
type Credential struct {
	Access              Secret
	Refresh             Secret
	TokenType           string
	Scope               string // "scope" field of the token response
	HasExpiresIn        bool
	HasRefreshToken     bool
	HasRefreshExpiresIn bool
	ExpiresIn           int64
	RefreshExpiresIn    int64
	ObtainedAt          time.Time
}

func credentialFrom(tr TokenResult, now time.Time) Credential {
	return Credential{
		Access: tr.Access, Refresh: tr.Refresh,
		TokenType: tr.TokenType, Scope: tr.Scope,
		HasExpiresIn: tr.HasExpiresIn, HasRefreshToken: tr.HasRefreshToken,
		HasRefreshExpiresIn: tr.HasRefreshExpiresIn,
		ExpiresIn:           tr.ExpiresIn, RefreshExpiresIn: tr.RefreshExpiresIn,
		ObtainedAt: now.UTC(),
	}
}

// Store is the credential-store port.
type Store interface {
	Load() (Credential, error)
	Save(Credential) error
	Delete() error
}

// storedWire is the keyring value. It is the only place secrets are
// serialized in clear, and it is only ever handed to the OS keyring.
type storedWire struct {
	AccessToken         string    `json:"access_token"`
	RefreshToken        string    `json:"refresh_token,omitempty"`
	TokenType           string    `json:"token_type,omitempty"`
	Scope               string    `json:"scope,omitempty"`
	HasExpiresIn        bool      `json:"has_expires_in"`
	HasRefreshToken     bool      `json:"has_refresh_token"`
	HasRefreshExpiresIn bool      `json:"has_refresh_token_expires_in"`
	ExpiresIn           int64     `json:"expires_in,omitempty"`
	RefreshExpiresIn    int64     `json:"refresh_token_expires_in,omitempty"`
	ObtainedAt          time.Time `json:"obtained_at"`
}

func encodeCredential(c Credential) ([]byte, error) {
	return json.Marshal(storedWire{
		AccessToken: c.Access.Reveal(), RefreshToken: c.Refresh.Reveal(),
		TokenType: c.TokenType, Scope: c.Scope,
		HasExpiresIn: c.HasExpiresIn, HasRefreshToken: c.HasRefreshToken,
		HasRefreshExpiresIn: c.HasRefreshExpiresIn,
		ExpiresIn:           c.ExpiresIn, RefreshExpiresIn: c.RefreshExpiresIn,
		ObtainedAt: c.ObtainedAt,
	})
}

func decodeCredential(b []byte) (Credential, error) {
	var w storedWire
	if err := json.Unmarshal(b, &w); err != nil {
		return Credential{}, fmt.Errorf("stored credential is not valid JSON")
	}
	if w.AccessToken == "" {
		return Credential{}, fmt.Errorf("stored credential has no access token")
	}
	return Credential{
		Access: NewSecret(w.AccessToken), Refresh: NewSecret(w.RefreshToken),
		TokenType: w.TokenType, Scope: w.Scope,
		HasExpiresIn: w.HasExpiresIn, HasRefreshToken: w.HasRefreshToken,
		HasRefreshExpiresIn: w.HasRefreshExpiresIn,
		ExpiresIn:           w.ExpiresIn, RefreshExpiresIn: w.RefreshExpiresIn,
		ObtainedAt: w.ObtainedAt,
	}, nil
}

// KeyringStore stores the credential in the OS keyring via zalando/go-keyring
// (Windows: Credential Manager through the WinCred API, no child process).
type KeyringStore struct {
	Service string
	Account string
}

func (k KeyringStore) Load() (Credential, error) {
	v, err := keyring.Get(k.Service, k.Account)
	if errors.Is(err, keyring.ErrNotFound) {
		return Credential{}, ErrNotFound
	}
	if err != nil {
		return Credential{}, fmt.Errorf("OS keyring read failed: %v", err)
	}
	return decodeCredential([]byte(v))
}

func (k KeyringStore) Save(c Credential) error {
	b, err := encodeCredential(c)
	if err != nil {
		return fmt.Errorf("encoding credential failed")
	}
	if err := keyring.Set(k.Service, k.Account, string(b)); err != nil {
		return fmt.Errorf("OS keyring write failed: %v", err)
	}
	return nil
}

func (k KeyringStore) Delete() error {
	err := keyring.Delete(k.Service, k.Account)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("OS keyring delete failed: %v", err)
	}
	return nil
}
