// Package gitcopytest is the test support of the real copier (UC-05 plan §5.1,
// D-6): a constructor that points the copier at a local server, and the local
// TLS git server itself. It is imported only by _test.go files and by the
// manual harness; the import-guard test enforces that no production file
// imports it.
package gitcopytest

import (
	"errors"
	"time"

	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy"
	"github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"
)

// Options are the non-production settings of a test copier. ScopeBase and
// CAFile are required.
type Options struct {
	ScopeBase    string
	CAFile       string
	OnStart      func(pid int)
	CancelDelay  time.Duration
	LowSpeedTime time.Duration
}

// New builds a copier for tests. It refuses an empty ScopeBase or CAFile, so it
// can never build a copier with production trust settings by accident.
func New(o Options) (*gitcopy.Copier, error) {
	if o.ScopeBase == "" {
		return nil, errors.New("gitcopytest: ScopeBase is required")
	}
	if o.CAFile == "" {
		return nil, errors.New("gitcopytest: CAFile is required")
	}
	return copier.New(copier.Options{ScopeBase: o.ScopeBase, CAFile: o.CAFile, OnStart: o.OnStart,
		CancelDelay: o.CancelDelay, LowSpeedTime: o.LowSpeedTime}), nil
}
