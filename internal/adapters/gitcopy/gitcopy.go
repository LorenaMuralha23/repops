// Package gitcopy is the production local copier: system git, isolated bare
// clone, verify, then rename (ADR-0006, UC-05). The implementation lives in
// the internal sub-package copier; this package exports only the Copier type
// and New(), so nothing outside a test can build a copier with non-production
// options (UC-05 plan §5.1, D-6).
package gitcopy

import "github.com/LorenaMuralha23/repops/internal/adapters/gitcopy/internal/copier"

// Copier implements ports.LocalCopier and ports.GitCheck. It is an alias, so a
// caller can hold the value without importing the internal package.
type Copier = copier.Copier

// New builds the production copier: the header scoped to https://github.com/,
// no test CA, git's low-speed abort at 300 s.
func New() *Copier { return copier.New(copier.Production()) }
