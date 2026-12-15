// Package copier is the implementation of the real local copier (UC-05, ADR-0006).
// Go's internal rule lets only packages below internal/adapters/gitcopy import
// it (UC-05 plan D-6): the production package gitcopy re-exports New() and the
// Copier type, and the test-support package gitcopytest builds copiers with
// non-production Options.
package copier

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/LorenaMuralha23/repops/internal/core/model"
	"github.com/LorenaMuralha23/repops/internal/core/ports"
	"github.com/LorenaMuralha23/repops/internal/core/text"
)

// Production values (plan §5.1, D-5).
const (
	// productionScope is the URL prefix of the scoped header and the clone URL.
	productionScope = "https://github.com/"
	// productionLowSpeedTime is http.lowSpeedTime in seconds.
	productionLowSpeedTime = 300 * time.Second
)

// Options are the settings that differ between production and tests. Only
// Production() is reachable from the shipped binary.
type Options struct {
	// ScopeBase is the URL prefix of the scoped header and the clone URL;
	// production "https://github.com/".
	ScopeBase string
	// CAFile is a PEM file trusted via http.sslCAInfo (and
	// http.schannelUseSSLCAInfo on Windows); production "".
	CAFile string
	// OnStart is called after each git process started and is in its job or
	// group; production nil.
	OnStart func(pid int)
	// CancelDelay delays RepOps' own termination after the parent context is
	// done (the external-kill cases of AC-22); production 0.
	CancelDelay time.Duration
	// LowSpeedTime is http.lowSpeedTime; production 300 s (D-5).
	LowSpeedTime time.Duration
}

// Production returns the options of the shipped binary.
func Production() Options {
	return Options{ScopeBase: productionScope, LowSpeedTime: productionLowSpeedTime}
}

// Copier is the real LocalCopier and GitCheck.
type Copier struct {
	opts Options

	// Seams for the package's own tests; New sets the production values.
	goos           string
	lookPath       func(file string) (string, error)
	observer       func(runInfo)
	forceFail      string        // a startTree failure stage to force, see run_windows.go
	versionTimeout time.Duration // the timeout of "git --version"

	mu  sync.Mutex
	git string // the resolved absolute path of git, set by the first successful check
}

var (
	_ ports.LocalCopier = (*Copier)(nil)
	_ ports.GitCheck    = (*Copier)(nil)
)

// New builds a copier. An empty ScopeBase and a zero LowSpeedTime take their
// production values, so a zero Options never builds a copier that talks to a
// different host than the production one by accident; gitcopytest.New refuses
// them instead.
func New(o Options) *Copier {
	if o.ScopeBase == "" {
		o.ScopeBase = productionScope
	}
	if o.LowSpeedTime <= 0 {
		o.LowSpeedTime = productionLowSpeedTime
	}
	// git takes whole seconds, and 0 disables its stall abort: round up (QA-S4-4).
	o.LowSpeedTime = (o.LowSpeedTime + time.Second - 1) / time.Second * time.Second
	return &Copier{opts: o, goos: runtime.GOOS, lookPath: lookPathGit, versionTimeout: cmdVersion.timeout()}
}

// Copy does the name and entry pre-checks (plan §5.5 steps 1 to 3), which start
// no git process and create nothing but the last level of the destination.
// Steps 4 to 7 (clone, verify, rename) arrive with slice 5; until then a copy
// that passes the pre-checks ends as an unclassified failure, which the
// executor never treats as a verified copy, so nothing is deleted.
func (c *Copier) Copy(ctx context.Context, access ports.Secret, r model.RepoSnapshot, folder string,
	onTempFolder func(path string)) ports.CopyResult {
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	_, res, ok := c.preChecks(folder, r, onTempFolder)
	if !ok {
		return res
	}
	if ctx.Err() != nil {
		return ports.CopyResult{Status: ports.CopyInterrupted}
	}
	if err := c.CheckGit(ctx); err != nil {
		if ctx.Err() != nil {
			return ports.CopyResult{Status: ports.CopyInterrupted}
		}
		return ports.CopyResult{Status: ports.CopyUnclassified, Text: text.Sanitize("git could not be run")}
	}
	return ports.CopyResult{Status: ports.CopyUnclassified,
		Text: text.Sanitize("unclassified git failure: the copy steps are not available in this build")}
}

// CheckReferences arrives with slice 5; until then it never reports a match.
func (c *Copier) CheckReferences(ctx context.Context, access ports.Secret, r model.RepoSnapshot,
	copyPath string) ports.RefResult {
	if ctx.Err() != nil {
		return ports.RefResult{Status: ports.RefsInterrupted}
	}
	return ports.RefResult{Status: ports.RefsUnclassified,
		Text: text.Sanitize("unclassified git failure: the reference check is not available in this build")}
}
