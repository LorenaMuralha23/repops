package main

import "fmt"

// Repo is a synthetic repository. Name and Description are UNTRUSTED raw
// strings (as they would come from the GitHub API) and must never be rendered
// without Sanitize.
type Repo struct {
	ID          int
	Name        string
	Description string
}

// Hostile payloads used by the fixtures (NFR-08). Exported for the tests.
const (
	payloadOSCTitle  = "\x1b]0;PWNED-TITLE\x07"                                          // OSC 0: set window title
	payloadOSC8      = "\x1b]8;;https://evil.example/\x1b\\click\x1b]8;;\x1b\\"          // OSC 8 hyperlink
	payloadClear     = "\x1b[2J\x1b[H"                                                   // clear screen + home
	payloadSGR       = "\x1b[31;5mRED-BLINK\x1b[0m"                                      // colour + blink
	payloadRLO       = "\xe2\x80\xae" + "gpj.exe"                                        // U+202E right-to-left override
	payloadCSI8bit   = "\u009b" + "31m"                                                  // C1 CSI
	payloadCRLF      = "line1\r\nline2"                                                  // CR LF
	payloadBell      = "\a\a\a"                                                          // BEL
	payloadZeroWidth = "zero\xe2\x80\x8bwidth\xe2\x81\xa6iso\xe2\x81\xa9\xe2\x80\xa8sep" // U+200B, U+2066, U+2069, U+2028
)

// fixedRepos are deterministic entries the exit criteria refer to by name.
var fixedRepos = []Repo{
	{Name: "Calculator", Description: "A calculator app"},
	{Name: "my-calc", Description: "Another calculator"},
	{Name: "clock", Description: "Shows the time"},
	{Name: "CALC-legacy", Description: "Upper-case match target"},
	{Name: "evil-osc-title" + payloadOSCTitle, Description: "desc " + payloadOSCTitle},
	{Name: "evil-osc8" + payloadOSC8, Description: payloadOSC8},
	{Name: "evil-clear" + payloadClear, Description: payloadClear + "cleared?"},
	{Name: "evil-sgr" + payloadSGR, Description: payloadSGR},
	{Name: "evil-rlo" + payloadRLO, Description: "bidi " + payloadRLO},
	{Name: "evil-c1" + payloadCSI8bit, Description: payloadCSI8bit},
	{Name: "evil-newline\nsecond-line", Description: payloadCRLF},
	{Name: "evil-cr\roverwrite", Description: "carriage\rreturn"},
	{Name: "evil-bell" + payloadBell, Description: payloadBell},
	{Name: "evil-zw" + payloadZeroWidth, Description: payloadZeroWidth},
	{Name: "evil-invalid-utf8-\xff\xfe", Description: "bad \xc3\x28 bytes"},
}

// Fixtures returns n synthetic repositories (n >= len(fixedRepos)). The first
// entries are fixedRepos; the rest are generated filler. IDs are 1..n.
func Fixtures(n int) []Repo {
	if n < len(fixedRepos) {
		n = len(fixedRepos)
	}
	repos := make([]Repo, 0, n)
	repos = append(repos, fixedRepos...)
	words := []string{"api", "web", "tool", "lib", "demo", "infra", "docs", "bot"}
	for i := len(repos); i < n; i++ {
		w := words[i%len(words)]
		repos = append(repos, Repo{
			Name:        fmt.Sprintf("%s-project-%03d", w, i),
			Description: fmt.Sprintf("Synthetic %s repository number %d", w, i),
		})
	}
	for i := range repos {
		repos[i].ID = i + 1
	}
	return repos
}
