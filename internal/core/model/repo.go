// Package model holds the domain values shared by the use cases (ADR-0002
// item 1).
package model

import "time"

// RepoSnapshot is one owned repository as listed (UC-02 §4.1, §4.2). It is a
// snapshot: later steps revalidate it by ID (BR-17). Every string is GitHub's
// raw text: sanitize it before display (NFR-08).
type RepoSnapshot struct {
	// ID is GitHub's stable repository identifier (databaseId). Kept for
	// UC-03..UC-06; never displayed.
	ID          int64
	Name        string
	Owner       string
	Visibility  string    // GitHub's value, e.g. "PUBLIC", "PRIVATE"
	Description string    // "" when GitHub reports none
	PushedAt    time.Time // zero: never pushed
	IsFork      bool
	IsArchived  bool
	// HasReadme: the default branch's root holds a README file (FR-06,
	// D-023, S-6).
	HasReadme bool
}
