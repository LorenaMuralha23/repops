package main

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// huhOptions controls the huh variant, so the tests can show the library
// defaults next to the configured workarounds.
type huhOptions struct {
	// DisableSelectAll applies the workaround Limit(len(repos)): huh only
	// disables its Ctrl+A select-all binding when a limit is set.
	DisableSelectAll bool
}

// huhModel wraps a huh.Form holding one MultiSelect (ADR-0007 option B).
// huh v2 forms are not tea.Model themselves (View returns string), so a thin
// wrapper is needed to run them under teatest.
type huhModel struct {
	form     *huh.Form
	ms       *huh.MultiSelect[int]
	selected *[]int
	total    int
	outcome  Outcome
}

func newHuhModel(repos []Repo, opt huhOptions) *huhModel {
	selected := new([]int)
	options := make([]huh.Option[int], len(repos))
	for i, r := range repos {
		// huh renders and filters on Option.Key, so the key must already be
		// sanitized. Toggling is matched by Key (see field_multiselect.go),
		// so keys must also be unique.
		options[i] = huh.NewOption(string(Sanitize(r.Name)), r.ID)
	}
	total := len(repos)
	ms := huh.NewMultiSelect[int]().
		Title("Select repositories").
		// Counter. Description (not Title) because huh replaces the title
		// with the filter input while filtering. The static initial value is
		// a workaround: huh only evaluates DescriptionFunc when the hash of
		// its bindings changes, and an empty slice hashes to 0 (the initial
		// stored hash), so without it the counter is missing until the first
		// toggle.
		Description(fmt.Sprintf("Selected: 0 of %d", total)).
		DescriptionFunc(func() string {
			return fmt.Sprintf("Selected: %d of %d", len(*selected), total)
		}, selected).
		Options(options...).
		Value(selected).
		Filterable(true).
		Height(18).
		Validate(func(v []int) error {
			if len(v) == 0 {
				return errors.New(msgEmptySelection)
			}
			return nil
		})
	if opt.DisableSelectAll {
		ms = ms.Limit(total)
	}
	form := huh.NewForm(huh.NewGroup(ms)).WithShowHelp(true).WithShowErrors(true)
	form.SubmitCmd = tea.Quit
	form.CancelCmd = tea.Quit
	return &huhModel{form: form, ms: ms, selected: selected, total: total}
}

func (m *huhModel) Init() tea.Cmd { return m.form.Init() }

func (m *huhModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if p, ok := msg.(probeMsg); ok {
		p.reply <- snapshotOf(m)
		return m, nil
	}
	f, cmd := m.form.Update(msg)
	if ff, ok := f.(*huh.Form); ok {
		m.form = ff
	}
	switch m.form.State {
	case huh.StateCompleted:
		m.outcome = OutcomeConfirmed
	case huh.StateAborted:
		m.outcome = OutcomeCancelled
	}
	return m, cmd
}

func (m *huhModel) render() string { return m.form.View() }

func (m *huhModel) View() tea.View {
	v := tea.NewView(m.form.View())
	v.AltScreen = true
	return v
}

func (m *huhModel) SelectedIDs() []int { return append([]int(nil), (*m.selected)...) }
