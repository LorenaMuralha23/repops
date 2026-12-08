package cli

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LorenaMuralha23/repops/internal/core/selection"
)

// viewEnding is how the selection view ended (UC-03 spec §4.6, plan §6.2).
// The model only ever sets endingContinue or endingCancel; endingError,
// endingCrash and endingNotStarted are the runner's classification.
type viewEnding int

const (
	endingPending    viewEnding = iota // the view is open
	endingContinue                     // Enter with >= 1 selected: the only ending with a set
	endingCancel                       // Esc with an empty filter, Ctrl+C, or a signal path
	endingError                        // terminal input or output error (runner only)
	endingCrash                        // a panic was recovered (runner crash flag only)
	endingNotStarted                   // interrupted before the view was first displayed (runner only)
)

// lockMods are key lock states the Windows console API reports with every
// key. They are not modifiers the user pressed, so key matching ignores them.
const lockMods = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// selectModel is the custom Bubble Tea model of the selection view (ADR-0007,
// plan §5.2). It owns the selection state from the program's goroutine.
//
// The ending is latched (QA-P3-01): it starts pending, the first continue or
// cancel sets it once, and from then on Update ignores every message and
// returns tea.Quit again, so keys still queued before the QuitMsg (an
// unmarked paste, type-ahead, key repeat) can neither change the ending nor
// the set. The set is built once, when Enter is processed.
type selectModel struct {
	sel      *selection.Selection
	loc      *time.Location // dates in the rows (UC-02 FR-06)
	width    int
	height   int
	offset   int  // position in Visible of the first entry row on screen
	emptyMsg bool // the empty-selection message is shown (S-8)
	ending   viewEnding
	set      selection.Set // built when the ending latched as continue
	// run is the runner's state (crash and first-frame flags, test hooks);
	// nil when the model is exercised without the runner.
	run *runState
}

func newSelectModel(sel *selection.Selection, loc *time.Location) *selectModel {
	if loc == nil {
		loc = time.Local
	}
	return &selectModel{sel: sel, loc: loc}
}

// Init starts no command: the view needs none besides tea.Quit.
func (m *selectModel) Init() tea.Cmd {
	if m.run != nil && m.run.test.onInit != nil {
		m.run.test.onInit()
	}
	return nil
}

// Update applies one message (plan §5.2). Every command it returns goes
// through the runner's safeCmd (plan §6.3).
func (m *selectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.run == nil {
		return m.update(msg)
	}
	var extra tea.Cmd
	if m.run.test.onUpdate != nil {
		extra = m.run.test.onUpdate(msg)
	}
	_, cmd := m.update(msg)
	if extra == nil {
		return m, m.run.safeCmd(cmd)
	}
	return m, m.run.safeCmd(tea.Sequence(m.run.safeCmd(extra), m.run.safeCmd(cmd)))
}

func (m *selectModel) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(crashMsg); ok {
		// A command panicked: the runner's flag decides the crash, whatever
		// the ending (QA-P3-01); the view only quits.
		if m.run != nil {
			m.run.crashed.Store(true)
		}
		return m, tea.Quit
	}
	// After an ending or a crash, every message only quits again.
	if m.ending != endingPending || (m.run != nil && m.run.crashed.Load()) {
		return m, tea.Quit
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		// Selection, filter and cursor entry are unchanged (S-7).
		m.width, m.height = msg.Width, msg.Height
	case tea.PasteMsg:
		// A marked paste only ever edits the filter (S-5).
		m.sel.TypeFilter(msg.Content)
	case tea.KeyPressMsg:
		m.key(msg)
	}
	m.scroll()
	if m.ending != endingPending {
		return m, tea.Quit
	}
	return m, nil
}

// key applies the S-3 key map. Keys are matched on Code and Mod, never on
// display strings. Unbound keys (Tab, function keys, Insert, Delete,
// Alt+letter, other Ctrl+letter including Ctrl+A) do nothing.
func (m *selectModel) key(k tea.KeyPressMsg) {
	mod := k.Mod &^ lockMods
	if mod == tea.ModCtrl {
		switch k.Code {
		case 'c':
			m.ending = endingCancel // D-050
		case 'u':
			m.sel.ClearFilter()
		}
		return
	}
	if k.Code == tea.KeySpace && (mod == 0 || mod == tea.ModShift) {
		// Shift+Space toggles too, so it never types a space (QA-P3-14).
		m.toggle()
		return
	}
	if mod == 0 {
		switch k.Code {
		case tea.KeyUp:
			m.sel.Move(-1)
			return
		case tea.KeyDown:
			m.sel.Move(1)
			return
		case tea.KeyPgUp:
			m.sel.Move(-m.entryRows())
			return
		case tea.KeyPgDown:
			m.sel.Move(m.entryRows())
			return
		case tea.KeyHome:
			m.sel.Home()
			return
		case tea.KeyEnd:
			m.sel.End()
			return
		case tea.KeyBackspace:
			m.sel.Backspace()
			return
		case tea.KeyEnter, tea.KeyKpEnter:
			m.enter()
			return
		case tea.KeyEscape:
			if m.sel.Filter() != "" {
				m.sel.ClearFilter()
			} else {
				m.ending = endingCancel
			}
			return
		}
	}
	// Printable text with no modifier, Shift, or AltGr (reported as
	// Ctrl+Alt with text, A-3) edits the filter. TypeFilter drops whatever
	// is not accepted (S-5); text that changes nothing keeps the cursor.
	if k.Text != "" && (mod == 0 || mod == tea.ModShift || mod == tea.ModCtrl|tea.ModAlt) {
		m.sel.TypeFilter(k.Text)
	}
}

// toggle toggles the cursor entry; the empty-selection message goes away
// when the selected count changes (S-8).
func (m *selectModel) toggle() {
	before := m.sel.Counts().Selected
	m.sel.Toggle()
	if m.sel.Counts().Selected != before {
		m.emptyMsg = false
	}
}

// enter is continue: with 0 selected the view shows the message and stays
// open (FR-13, S-8); otherwise the set is built once and the ending latched.
func (m *selectModel) enter() {
	set, ok := m.sel.Continue()
	if !ok {
		m.emptyMsg = true
		return
	}
	m.set = set
	m.ending = endingContinue
}

// scroll keeps the cursor entry on screen (NFR-09) and fills the rows when
// the list is long enough.
func (m *selectModel) scroll() {
	rows := m.entryRows()
	n := len(m.sel.Visible())
	c := max(m.sel.Cursor(), 0)
	if c < m.offset {
		m.offset = c
	}
	if c >= m.offset+rows {
		m.offset = c - rows + 1
	}
	m.offset = max(min(m.offset, n-rows), 0)
}

// View renders the view in the alternate screen. No mouse mode, focus
// reporting or window title is ever set (S-10); bracketed paste stays on.
func (m *selectModel) View() tea.View {
	if m.run != nil {
		m.run.viewed(m.ending)
	}
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}
