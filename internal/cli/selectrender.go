package cli

import "strings"

// RepOps' own copy in the selection view (UC-03 plan §5.3, D-8). Every
// string here is ASCII (QA-P3-03); the truncation mark (width.go) is the only
// non-ASCII character the view adds. Final wording is reviewed under AC-23.
const (
	viewSelected     viewConst = " selected"
	viewHiddenOpen   viewConst = " ("
	viewHiddenClose  viewConst = " hidden)"
	viewOf           viewConst = " of "
	viewSep          viewConst = " | "
	viewMatch        viewConst = " match"
	viewMatches      viewConst = " matches"
	viewHidden       viewConst = " hidden"
	viewSlash        viewConst = "/"
	viewFilterLabel  viewConst = "Filter: "
	viewFilterEmpty  viewConst = "(type to filter)"
	viewEmptyMessage viewConst = "Select at least one repository to continue."
	viewNoMatch      viewConst = "No repositories match"
	viewTooSmall     viewConst = "Terminal too small: enlarge it to at least 40x8."
	viewKeyHelp      viewConst = "space toggle | enter continue | esc clear filter/cancel | ctrl+c cancel | type to filter"
	viewCursorMark   viewConst = "> "
	viewNoCursor     viewConst = "  "
	viewMarkOn       viewConst = "[x] "
	viewMarkOff      viewConst = "[ ] "
	viewFieldSep     viewConst = "  "
	viewFork         viewConst = "fork: "
	viewArchived     viewConst = "archived: "
	viewReadme       viewConst = "README: "
)

// lineBreak separates the view's lines; the renderer turns it into its own
// cursor movement.
const lineBreak = "\n"

// Layout sizes (S-7, plan §5.3).
const (
	minViewWidth  = 40 // full guarantee from 40x8 upward
	minViewHeight = 8
	headerLines   = 3  // counter, filter, status
	footerLines   = 1  // key help
	maxNameColumn = 40 // the name column is padded to at most this width
	visColumn     = 7  // "private"
	pushedColumn  = 17 // "pushed 2026-02-28"
)

// entryRows is the number of entry rows on screen; PgUp/PgDn move by it
// (A-9). It is at least 1, so the keys still move below the minimum size.
func (m *selectModel) entryRows() int {
	if m.tooSmall() {
		return 1
	}
	return m.height - headerLines - footerLines
}

func (m *selectModel) tooSmall() bool { return m.width < minViewWidth || m.height < minViewHeight }

// render lays the view out (S-6, S-7, S-12): at most height lines, each
// clipped to width - 1 columns (the right margin of plan §5.4, D-7).
func (m *selectModel) render() string {
	lineWidth := m.width - 1
	var lines []string
	if m.tooSmall() {
		// Counter first (best effort), then the message; as many lines as
		// the height allows (none at height 0).
		lines = append(lines, m.counterLine(lineWidth), clip(fromConst(viewTooSmall), lineWidth))
		return strings.Join(lines[:min(len(lines), max(m.height, 0))], lineBreak)
	}
	lines = append(lines, m.counterLine(lineWidth), m.filterLine(lineWidth))
	status := ""
	if m.emptyMsg {
		status = clip(fromConst(viewEmptyMessage), lineWidth)
	}
	lines = append(lines, status)
	lines = append(lines, m.entryLines(lineWidth)...)
	lines = append(lines, clip(fromConst(viewKeyHelp), lineWidth))
	return strings.Join(lines, lineBreak)
}

// counterLine: "N selected of T", and while a filter is active
// "N selected (H hidden) of T | M match(es)" (S-6, S-12, A-10). If that does
// not fit, the compact "N selected | H hidden | M/T"; then clipped.
func (m *selectModel) counterLine(w int) string {
	c := m.sel.Counts()
	active := m.sel.Filter() != ""
	if !active {
		return clip(join(number(c.Selected), fromConst(viewSelected), fromConst(viewOf), number(c.Total)), w)
	}
	matchWord := fromConst(viewMatches)
	if c.Matches == 1 {
		matchWord = fromConst(viewMatch)
	}
	full := join(number(c.Selected), fromConst(viewSelected), fromConst(viewHiddenOpen), number(c.Hidden),
		fromConst(viewHiddenClose), fromConst(viewOf), number(c.Total), fromConst(viewSep), number(c.Matches), matchWord)
	if displayWidth(full.s) <= w {
		return full.s
	}
	compact := join(number(c.Selected), fromConst(viewSelected), fromConst(viewSep), number(c.Hidden),
		fromConst(viewHidden), fromConst(viewSep), number(c.Matches), fromConst(viewSlash), number(c.Total))
	return clip(compact, w)
}

// filterLine shows the filter sanitized (spec §4.4); a long filter shows its
// end (A-12).
func (m *selectModel) filterLine(w int) string {
	label := fromConst(viewFilterLabel)
	f := m.sel.Filter()
	if f == "" {
		return clip(join(label, fromConst(viewFilterEmpty)), w)
	}
	rest := w - displayWidth(label.s)
	if rest <= 0 {
		return clip(label, w)
	}
	return label.s + clipLeft(safe(f), rest)
}

// entryLines are the entry rows on screen, or "No repositories match"
// (FR-10). Each entry is one row (S-7): cursor mark, selection mark (text,
// not color), name first, then the UC-02 fields formatted as "repops list"
// does; the whole row is clipped, so the name is clipped last.
func (m *selectModel) entryLines(w int) []string {
	visible := m.sel.Visible()
	if len(visible) == 0 {
		return []string{clip(fromConst(viewNoMatch), w)}
	}
	rows := m.entryRows()
	end := min(m.offset+rows, len(visible))
	shown := visible[m.offset:end]

	nameCol := 0
	names := make([]viewText, len(shown))
	for i, idx := range shown {
		names[i] = safe(m.sel.Entry(idx).Name)
		nameCol = max(nameCol, displayWidth(names[i].s))
	}
	nameCol = min(nameCol, maxNameColumn)

	cursor := m.sel.Cursor()
	lines := make([]string, 0, len(shown))
	for i, idx := range shown {
		e := m.sel.Entry(idx)
		cur := fromConst(viewNoCursor)
		if m.offset+i == cursor {
			cur = fromConst(viewCursorMark)
		}
		mark := fromConst(viewMarkOff)
		if m.sel.IsSelected(idx) {
			mark = fromConst(viewMarkOn)
		}
		row := join(cur, mark, padRight(names[i], nameCol),
			fromConst(viewFieldSep), padRight(safe(visibility(e.Visibility)), visColumn),
			fromConst(viewFieldSep), fromConst(viewFork), safe(yesNo(e.IsFork)),
			fromConst(viewFieldSep), fromConst(viewArchived), safe(yesNo(e.IsArchived)),
			fromConst(viewFieldSep), fromConst(viewReadme), padRight(safe(yesNo(e.HasReadme)), 3),
			fromConst(viewFieldSep), padRight(safe(pushed(e.PushedAt, m.loc)), pushedColumn),
			fromConst(viewFieldSep), safe(description(e.Description)))
		lines = append(lines, clip(row, w))
	}
	return lines
}
