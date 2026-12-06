//go:build windows

package main

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// TestKeyringStore_Windows exercises the real Windows Credential Manager with
// a test-only service name and fake token values, and always cleans up.
func TestKeyringStore_Windows(t *testing.T) {
	service := fmt.Sprintf("repops-poc2-test-%d", time.Now().UnixNano())
	k := KeyringStore{Service: service, Account: "test-account"}
	t.Cleanup(func() { _ = k.Delete() })

	if _, err := k.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load on empty entry: err=%v, want ErrNotFound", err)
	}
	if err := k.Delete(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete on empty entry: err=%v, want ErrNotFound", err)
	}

	at, rt := randTok("gho_"), randTok("ghr_")
	in := Credential{
		Access: NewSecret(at), Refresh: NewSecret(rt), TokenType: "bearer", Scope: "repo",
		HasExpiresIn: true, HasRefreshToken: true, HasRefreshExpiresIn: true,
		ExpiresIn: 28800, RefreshExpiresIn: 15897600,
		ObtainedAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
	}
	if err := k.Save(in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := k.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if out.Access.Reveal() != at || out.Refresh.Reveal() != rt || out.Scope != "repo" ||
		!out.HasExpiresIn || out.ExpiresIn != 28800 || !out.ObtainedAt.Equal(in.ObtainedAt) {
		t.Fatalf("round trip mismatch") // values deliberately not printed
	}

	// Overwrite (token replacement, QA-A10).
	at2 := randTok("gho_")
	in.Access = NewSecret(at2)
	if err := k.Save(in); err != nil {
		t.Fatalf("Save (replace): %v", err)
	}
	if out, _ := k.Load(); out.Access.Reveal() != at2 {
		t.Fatalf("replacement not stored")
	}

	if err := k.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := k.Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load after Delete: err=%v, want ErrNotFound", err)
	}

	// Size: a realistic entry is far below the 2,560-byte WinCred blob limit.
	b, _ := encodeCredential(in)
	t.Logf("encoded entry size: %d bytes (WinCred limit 2560)", len(b))
	if len(b) > 2560 {
		t.Fatalf("entry too large")
	}
}
