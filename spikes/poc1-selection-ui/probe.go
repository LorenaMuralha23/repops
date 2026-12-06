package main

// Test support kept in the main package so both UI variants can answer it.
// A probeMsg is processed in order with key messages by the Bubble Tea event
// loop, so a test can inspect the model state between keystrokes of a single
// running program.

type selectionUI interface {
	render() string
	SelectedIDs() []int
}

type snapshot struct {
	View        string // plain rendered content (model View, not the terminal stream)
	SelectedIDs []int
	Outcome     Outcome
}

type probeMsg struct{ reply chan snapshot }

func snapshotOf(m selectionUI) snapshot {
	s := snapshot{View: m.render(), SelectedIDs: m.SelectedIDs()}
	switch v := m.(type) {
	case *customModel:
		s.Outcome = v.outcome
	case *huhModel:
		s.Outcome = v.outcome
	}
	return s
}
