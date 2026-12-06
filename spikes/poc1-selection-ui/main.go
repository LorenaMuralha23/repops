// Command poc1 is a THROWAWAY spike for RepOps PoC-1 (Issue #8, ADR-0007).
// It is not production code. It uses synthetic repositories only and makes
// no network calls.
//
// Usage:
//
//	go run . -ui custom   # custom Bubble Tea model
//	go run . -ui huh      # huh MultiSelect (with select-all workaround)
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	ui := flag.String("ui", "custom", "selection UI: custom | huh")
	n := flag.Int("n", 200, "number of synthetic repositories")
	flag.Parse()

	repos := Fixtures(*n)
	var model tea.Model
	switch *ui {
	case "custom":
		model = newCustomModel(repos)
	case "huh":
		model = newHuhModel(repos, huhOptions{DisableSelectAll: true})
	default:
		fmt.Fprintf(os.Stderr, "unknown -ui %q (want custom or huh)\n", *ui)
		os.Exit(2)
	}

	final, err := tea.NewProgram(model).Run()
	if err != nil && !errors.Is(err, tea.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	var outcome Outcome
	var ids []int
	switch m := final.(type) {
	case *customModel:
		outcome, ids = m.outcome, m.SelectedIDs()
	case *huhModel:
		outcome, ids = m.outcome, m.SelectedIDs()
	}
	if outcome != OutcomeConfirmed {
		fmt.Println("Cancelled. Nothing was selected or changed.")
		os.Exit(130)
	}
	byID := make(map[int]Repo, len(repos))
	for _, r := range repos {
		byID[r.ID] = r
	}
	fmt.Printf("Selected %d repositories:\n", len(ids))
	for _, id := range ids {
		fmt.Printf("  - %s\n", Sanitize(byID[id].Name))
	}
}
