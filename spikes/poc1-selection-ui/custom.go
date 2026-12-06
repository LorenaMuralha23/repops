package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Outcome of a selection session.
type Outcome int

const (
	OutcomePending Outcome = iota
	OutcomeConfirmed
	OutcomeCancelled
)

const (
	msgNoMatch        = "No repositories match"
	msgEmptySelection = "Select at least one repository to continue."
	headerLines       = 4 // title, filter, counter, status/message line
	footerLines       = 1 // key help
)

type item struct {
	id       int
	name     SafeText // sanitized display name; also what the filter matches
	lower    string   // strings.ToLower(name), cached
	desc     SafeText
	selected bool
}

// customModel is the custom Bubble Tea selection list (ADR-0007 option A).
//
// Keys: type to filter (always active), Backspace edits, Ctrl+U clears the
// filter, Up/Down move, Space toggles the highlighted repository, Enter
// continues, Esc clears a non-empty filter or cancels, Ctrl+C cancels.
// There is deliberately no select-all binding (FR-09).
type customModel struct {
	items    []item
	visible  []int // indexes into items matching the filter, in order
	filter   string
	cursor   int // index into visible
	offset   int // first visible row of the scrolling window
	width    int
	height   int
	message  string
	selected int
	outcome  Outcome
}

func newCustomModel(repos []Repo) *customModel {
	m := &customModel{width: 80, height: 24}
	m.items = make([]item, len(repos))
	for i, r := range repos {
		n := Sanitize(r.Name)
		m.items[i] = item{id: r.ID, name: n, lower: strings.ToLower(string(n)), desc: Sanitize(r.Description)}
	}
	m.applyFilter()
	return m
}

func (m *customModel) Init() tea.Cmd { return nil }

func (m *customModel) applyFilter() {
	f := strings.ToLower(m.filter)
	m.visible = m.visible[:0]
	for i, it := range m.items {
		if f == "" || strings.Contains(it.lower, f) {
			m.visible = append(m.visible, i)
		}
	}
	if m.cursor >= len(m.visible) {
		m.cursor = max(len(m.visible)-1, 0)
	}
	m.offset = 0
	m.ensureCursorVisible()
}

func (m *customModel) listHeight() int {
	return max(m.height-headerLines-footerLines, 1)
}

func (m *customModel) ensureCursorVisible() {
	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
}

func (m *customModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureCursorVisible()
	case tea.PasteMsg:
		m.setFilter(m.filter + stripControls(msg.Content))
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case probeMsg:
		msg.reply <- snapshotOf(m)
	}
	return m, nil
}

func (m *customModel) setFilter(f string) {
	if f == m.filter {
		return
	}
	m.filter = f
	m.message = ""
	m.applyFilter()
}

func (m *customModel) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.Keystroke() {
	case "ctrl+c":
		m.outcome = OutcomeCancelled
		return m, tea.Quit
	case "esc":
		if m.filter != "" {
			m.setFilter("")
			return m, nil
		}
		m.outcome = OutcomeCancelled
		return m, tea.Quit
	case "enter":
		if m.selected == 0 {
			m.message = msgEmptySelection
			return m, nil
		}
		m.outcome = OutcomeConfirmed
		return m, tea.Quit
	case "up":
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
		}
	case "down":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.ensureCursorVisible()
		}
	case "space":
		if len(m.visible) > 0 {
			it := &m.items[m.visible[m.cursor]]
			it.selected = !it.selected
			if it.selected {
				m.selected++
			} else {
				m.selected--
			}
			m.message = ""
		}
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.setFilter(string(r[:len(r)-1]))
		}
	case "ctrl+u":
		m.setFilter("")
	default:
		if k.Mod == 0 || k.Mod == tea.ModShift {
			if t := stripControls(k.Text); t != "" {
				m.setFilter(m.filter + t)
			}
		}
	}
	return m, nil
}

var (
	styleTitle = lipgloss.NewStyle().Bold(true)
	styleFaint = lipgloss.NewStyle().Faint(true)
	styleWarn  = lipgloss.NewStyle().Bold(true)
)

func (m *customModel) render() string {
	w := max(m.width, 10)
	clip := lipgloss.NewStyle().MaxWidth(w)
	lines := make([]string, 0, m.height)
	lines = append(lines,
		styleTitle.Render("Select repositories"),
		"Filter: "+string(Sanitize(m.filter)),
		fmt.Sprintf("Selected: %d of %d", m.selected, len(m.items)),
	)
	status := m.message
	if len(m.visible) == 0 {
		status = msgNoMatch
	}
	lines = append(lines, styleWarn.Render(status))

	h := m.listHeight()
	for row := m.offset; row < len(m.visible) && row < m.offset+h; row++ {
		it := m.items[m.visible[row]]
		cursor, box := "  ", "[ ]"
		if row == m.cursor {
			cursor = "> "
		}
		if it.selected {
			box = "[x]"
		}
		line := cursor + box + " " + string(it.name)
		if it.desc != "" {
			line += "  " + styleFaint.Render(string(it.desc))
		}
		lines = append(lines, line)
	}
	for len(lines) < headerLines+h {
		lines = append(lines, "")
	}
	lines = append(lines, styleFaint.Render("type: filter  space: toggle  enter: continue  esc: clear filter/cancel  ctrl+c: cancel"))
	for i := range lines {
		lines[i] = clip.Render(lines[i])
	}
	return strings.Join(lines, "\n")
}

func (m *customModel) View() tea.View {
	if m.outcome != OutcomePending {
		return tea.NewView("")
	}
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// SelectedIDs returns the IDs of the selected repositories in list order.
func (m *customModel) SelectedIDs() []int {
	var ids []int
	for _, it := range m.items {
		if it.selected {
			ids = append(ids, it.id)
		}
	}
	return ids
}
