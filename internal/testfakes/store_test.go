package testfakes

import (
	"testing"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

func TestFakeStoreContract(t *testing.T) {
	StoreContract(t, func(*testing.T) ports.CredentialStore { return NewStore() })
}
