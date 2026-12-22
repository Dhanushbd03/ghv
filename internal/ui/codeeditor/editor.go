package codeeditor

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/diff"
	"github.com/dhanush/github-viewer/internal/theme"
)

type undoSnap struct {
	lines     []string
	cursorRow int
	cursorCol int
}

// Model is a fast, lightweight, VS Code-styled built-in terminal code editor
// with live syntax highlighting, undo, mouse click-to-cursor, and Ctrl+S saving.
type Model struct {
	Open        bool
	RelPath     string
	AbsPath     string
	RepoLabel   string
	TabWidth    int
	Highlighter *diff.Highlighter

	Lines     []string
	Conflicts []diff.ConflictBlock
	CursorRow int // 0-indexed line
	CursorCol int // 0-indexed rune column
	ScrollY   int
	HScroll   int
	Dirty     bool
	undoStack []undoSnap
}

// New creates a new built-in code editor instance.
func New(hl *diff.Highlighter, tabWidth int) *Model {
	if tabWidth <= 0 {
		tabWidth = 4
	}
	return &Model{
		TabWidth:    tabWidth,
		Highlighter: hl,
	}
}

// LoadFile reads absPath into the built-in editor and jumps to targetLine (1-indexed).
func (m *Model) LoadFile(repoLabel, relPath, absPath string, targetLine int) error {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return err
	}
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}

	m.Open = true
	m.RepoLabel = repoLabel
	m.RelPath = relPath
	m.AbsPath = absPath
	m.Lines = lines
	m.Dirty = false
	m.undoStack = nil
	m.HScroll = 0
	m.recomputeConflicts()

	if targetLine < 1 {
		targetLine = 1
	}
	if targetLine > len(lines) {
		targetLine = len(lines)
	}
	m.CursorRow = targetLine - 1
	m.CursorCol = 0
	m.ScrollY = maxInt(0, m.CursorRow-8)
	return nil
}

func (m *Model) recomputeConflicts() {
	m.Conflicts = diff.ParseConflicts(m.Lines)
}

// ConflictCount returns the number of unresolved merge conflict blocks in the buffer.
func (m *Model) ConflictCount() int {
	return len(m.Conflicts)
}

// ActiveConflict returns the conflict block enclosing CursorRow, or the next conflict block
// at or after CursorRow (wrapping around to the first block) if any conflicts exist.
func (m *Model) ActiveConflict() (diff.ConflictBlock, int, bool) {
	if len(m.Conflicts) == 0 {
		return diff.ConflictBlock{}, -1, false
	}
	for i, b := range m.Conflicts {
		if m.CursorRow >= b.StartLine && m.CursorRow <= b.EndLine {
			return b, i, true
		}
	}
	for i, b := range m.Conflicts {
		if b.StartLine >= m.CursorRow {
			return b, i, true
		}
	}
	return m.Conflicts[0], 0, true
}

// ResolveBlock resolves conflict block at index idx using choice.
func (m *Model) ResolveBlock(idx int, choice diff.ConflictChoice) bool {
	if idx < 0 || idx >= len(m.Conflicts) {
		return false
	}
	b := m.Conflicts[idx]
	m.pushUndo()
	m.Lines = diff.ResolveConflict(m.Lines, b, choice)
	if len(m.Lines) == 0 {
		m.Lines = []string{""}
	}
	m.CursorRow = minInt(b.StartLine, len(m.Lines)-1)
	m.CursorCol = 0
	m.Dirty = true
	m.recomputeConflicts()
	return true
}

// ResolveActive resolves the active (or nearest) merge conflict block using choice.
func (m *Model) ResolveActive(choice diff.ConflictChoice) bool {
	_, idx, ok := m.ActiveConflict()
	if !ok {
		return false
	}
	return m.ResolveBlock(idx, choice)
}

// ResolveAll resolves every merge conflict block in the buffer using choice.
func (m *Model) ResolveAll(choice diff.ConflictChoice) int {
	if len(m.Conflicts) == 0 {
		return 0
	}
	m.pushUndo()
	resolved, n := diff.ResolveAllConflicts(m.Lines, choice)
	if len(resolved) == 0 {
		resolved = []string{""}
	}
	m.Lines = resolved
	m.CursorRow = minInt(m.CursorRow, len(m.Lines)-1)
	m.clampCol()
	m.Dirty = true
	m.recomputeConflicts()
	return n
}

// JumpNextConflict moves the cursor to the next merge conflict block.
func (m *Model) JumpNextConflict(viewH int) bool {
	if len(m.Conflicts) == 0 {
		return false
	}
	for _, b := range m.Conflicts {
		if b.StartLine > m.CursorRow {
			m.CursorRow = b.StartLine
			m.CursorCol = 0
			m.ensureVisible(viewH, 80)
			return true
		}
	}
	m.CursorRow = m.Conflicts[0].StartLine
	m.CursorCol = 0
	m.ensureVisible(viewH, 80)
	return true
}

// JumpPrevConflict moves the cursor to the previous merge conflict block.
func (m *Model) JumpPrevConflict(viewH int) bool {
	if len(m.Conflicts) == 0 {
		return false
	}
	for i := len(m.Conflicts) - 1; i >= 0; i-- {
		if m.Conflicts[i].StartLine < m.CursorRow {
			m.CursorRow = m.Conflicts[i].StartLine
			m.CursorCol = 0
			m.ensureVisible(viewH, 80)
			return true
		}
	}
	m.CursorRow = m.Conflicts[len(m.Conflicts)-1].StartLine
	m.CursorCol = 0
	m.ensureVisible(viewH, 80)
	return true
}

// Save writes the current buffer back to disk.
func (m *Model) Save() error {
	if !m.Open || m.AbsPath == "" {
		return nil
	}
	content := strings.Join(m.Lines, "\n")
	if err := os.WriteFile(m.AbsPath, []byte(content), 0o644); err != nil {
		return err
	}
	m.Dirty = false
	return nil
}

// Close closes the built-in editor view.
func (m *Model) Close() {
	m.Open = false
}

func (m *Model) pushUndo() {
	cp := make([]string, len(m.Lines))
	copy(cp, m.Lines)
	m.undoStack = append(m.undoStack, undoSnap{
		lines:     cp,
		cursorRow: m.CursorRow,
		cursorCol: m.CursorCol,
	})
	if len(m.undoStack) > 100 {
		m.undoStack = m.undoStack[1:]
	}
}

func (m *Model) Undo() bool {
	if len(m.undoStack) == 0 {
		return false
	}
	last := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]
	m.Lines = last.lines
	m.CursorRow = last.cursorRow
	m.CursorCol = last.cursorCol
	m.Dirty = true
	m.recomputeConflicts()
	return true
}

// HandleKey processes keyboard editing events inside the built-in editor.
func (m *Model) HandleKey(msg tea.KeyMsg, viewH, viewW int) {
	if len(m.Lines) == 0 {
		m.Lines = []string{""}
	}
	key := msg.String()
	switch key {
	case "up":
		if m.CursorRow > 0 {
			m.CursorRow--
			m.clampCol()
		}
	case "down":
		if m.CursorRow < len(m.Lines)-1 {
			m.CursorRow++
			m.clampCol()
		}
	case "left":
		if m.CursorCol > 0 {
			m.CursorCol--
		} else if m.CursorRow > 0 {
			m.CursorRow--
			m.CursorCol = len([]rune(m.Lines[m.CursorRow]))
		}
	case "right":
		lineLen := len([]rune(m.Lines[m.CursorRow]))
		if m.CursorCol < lineLen {
			m.CursorCol++
		} else if m.CursorRow < len(m.Lines)-1 {
			m.CursorRow++
			m.CursorCol = 0
		}
	case "home":
		m.CursorCol = 0
	case "end":
		m.CursorCol = len([]rune(m.Lines[m.CursorRow]))
	case "pgup":
		m.CursorRow = maxInt(0, m.CursorRow-maxInt(1, viewH/2))
		m.clampCol()
	case "pgdown":
		m.CursorRow = minInt(len(m.Lines)-1, m.CursorRow+maxInt(1, viewH/2))
		m.clampCol()
	case "ctrl+z":
		m.Undo()
	case "alt+1":
		m.ResolveActive(diff.AcceptCurrent)
	case "alt+2":
		m.ResolveActive(diff.AcceptIncoming)
	case "alt+3":
		m.ResolveActive(diff.AcceptBoth)
	case "f7", "alt+down":
		m.JumpNextConflict(viewH)
	case "shift+f7", "alt+up":
		m.JumpPrevConflict(viewH)
	case "ctrl+d":
		// Delete current line (VS Code / classic shortcut)
		m.pushUndo()
		if len(m.Lines) == 1 {
			m.Lines[0] = ""
			m.CursorCol = 0
		} else {
			m.Lines = append(m.Lines[:m.CursorRow], m.Lines[m.CursorRow+1:]...)
			if m.CursorRow >= len(m.Lines) {
				m.CursorRow = len(m.Lines) - 1
			}
			m.clampCol()
		}
		m.Dirty = true
	case "enter":
		m.pushUndo()
		runes := []rune(m.Lines[m.CursorRow])
		before := string(runes[:m.CursorCol])
		after := string(runes[m.CursorCol:])
		// Preserve leading indentation (VS Code auto-indent).
		indent := leadingIndent(before)
		m.Lines[m.CursorRow] = before
		newLine := indent + after
		m.Lines = append(m.Lines[:m.CursorRow+1], append([]string{newLine}, m.Lines[m.CursorRow+1:]...)...)
		m.CursorRow++
		m.CursorCol = len([]rune(indent))
		m.Dirty = true
	case "backspace":
		m.pushUndo()
		if m.CursorCol > 0 {
			runes := []rune(m.Lines[m.CursorRow])
			m.Lines[m.CursorRow] = string(runes[:m.CursorCol-1]) + string(runes[m.CursorCol:])
			m.CursorCol--
			m.Dirty = true
		} else if m.CursorRow > 0 {
			prevRunes := []rune(m.Lines[m.CursorRow-1])
			m.Lines[m.CursorRow-1] = m.Lines[m.CursorRow-1] + m.Lines[m.CursorRow]
			m.Lines = append(m.Lines[:m.CursorRow], m.Lines[m.CursorRow+1:]...)
			m.CursorRow--
			m.CursorCol = len(prevRunes)
			m.Dirty = true
		}
	case "delete":
		m.pushUndo()
		runes := []rune(m.Lines[m.CursorRow])
		if m.CursorCol < len(runes) {
			m.Lines[m.CursorRow] = string(runes[:m.CursorCol]) + string(runes[m.CursorCol+1:])
			m.Dirty = true
		} else if m.CursorRow < len(m.Lines)-1 {
			m.Lines[m.CursorRow] = m.Lines[m.CursorRow] + m.Lines[m.CursorRow+1]
			m.Lines = append(m.Lines[:m.CursorRow+1], m.Lines[m.CursorRow+2:]...)
			m.Dirty = true
		}
	case "tab":
		m.pushUndo()
		m.insertRunes([]rune("\t"))
	default:
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
			m.pushUndo()
			m.insertRunes(msg.Runes)
		} else if msg.Type == tea.KeySpace {
			m.pushUndo()
			m.insertRunes([]rune{' '})
		}
	}

	m.recomputeConflicts()
	m.ensureVisible(viewH, maxInt(10, viewW-8))
}

func (m *Model) insertRunes(ins []rune) {
	runes := []rune(m.Lines[m.CursorRow])
	out := make([]rune, 0, len(runes)+len(ins))
	out = append(out, runes[:m.CursorCol]...)
	out = append(out, ins...)
	out = append(out, runes[m.CursorCol:]...)
	m.Lines[m.CursorRow] = string(out)
	m.CursorCol += len(ins)
	m.Dirty = true
}

// ClickAt positions the cursor based on mouse coordinates relative to the editor body.
// If the user clicks an inline conflict CodeLens action on a "<<<<<<<" header line,
// it resolves that conflict block and returns the action label ("current", "incoming", or "both").
func (m *Model) ClickAt(relX, relY int) string {
	row := m.ScrollY + relY
	if row < 0 {
		row = 0
	}
	if row >= len(m.Lines) {
		row = maxInt(0, len(m.Lines)-1)
	}
	m.CursorRow = row

	const gutterW = 7
	// Check if user clicked an inline conflict CodeLens button on a "<<<<<<<" header line.
	if role, blkIdx := diff.ClassifyConflictLine(m.Conflicts, row); role == diff.RoleCurrentHeader {
		lineCols := len([]rune(m.Lines[row]))
		lensStart := gutterW + lineCols - m.HScroll + 2
		// Inline lens text: "[1:Current] [2:Incoming] [3:Both]"
		if relX >= lensStart && relX < lensStart+11 {
			m.ResolveBlock(blkIdx, diff.AcceptCurrent)
			return "current"
		}
		if relX >= lensStart+12 && relX < lensStart+24 {
			m.ResolveBlock(blkIdx, diff.AcceptIncoming)
			return "incoming"
		}
		if relX >= lensStart+25 && relX < lensStart+33 {
			m.ResolveBlock(blkIdx, diff.AcceptBoth)
			return "both"
		}
	}

	visCol := m.HScroll + maxInt(0, relX-gutterW)
	// Map visual column (accounting for tabs) back to rune index.
	col := 0
	runeIdx := 0
	for _, r := range []rune(m.Lines[m.CursorRow]) {
		rw := 1
		if r == '\t' {
			rw = m.TabWidth - (col % m.TabWidth)
		}
		if col+rw > visCol {
			break
		}
		col += rw
		runeIdx++
	}
	m.CursorCol = runeIdx
	m.clampCol()
	return ""
}

// Scroll scrolls vertically by delta lines.
func (m *Model) Scroll(delta, viewH int) {
	m.ScrollY += delta
	maxScroll := maxInt(0, len(m.Lines)-viewH)
	if m.ScrollY < 0 {
		m.ScrollY = 0
	}
	if m.ScrollY > maxScroll {
		m.ScrollY = maxScroll
	}
}

func (m *Model) clampCol() {
	if m.CursorRow < 0 || m.CursorRow >= len(m.Lines) {
		return
	}
	n := len([]rune(m.Lines[m.CursorRow]))
	if m.CursorCol > n {
		m.CursorCol = n
	}
	if m.CursorCol < 0 {
		m.CursorCol = 0
	}
}

func (m *Model) ensureVisible(viewH, codeW int) {
	if viewH > 0 {
		if m.CursorRow < m.ScrollY {
			m.ScrollY = m.CursorRow
		}
		if m.CursorRow >= m.ScrollY+viewH {
			m.ScrollY = m.CursorRow - viewH + 1
		}
		if m.ScrollY < 0 {
			m.ScrollY = 0
		}
	}
	visCol := m.visualCol(m.CursorRow, m.CursorCol)
	if visCol < m.HScroll {
		m.HScroll = visCol
	}
	if codeW > 0 && visCol >= m.HScroll+codeW {
		m.HScroll = visCol - codeW + 1
	}
}

func (m *Model) visualCol(row, runeCol int) int {
	if row < 0 || row >= len(m.Lines) {
		return 0
	}
	col := 0
	for i, r := range []rune(m.Lines[row]) {
		if i >= runeCol {
			break
		}
		if r == '\t' {
			col += m.TabWidth - (col % m.TabWidth)
		} else {
			col++
		}
	}
	return col
}

// Render draws the built-in VS Code-style code editor (Breadcrumb + Toolbar + Syntax-highlighted lines + Block cursor).
func (m *Model) Render(p theme.Palette, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	var out []string
	out = append(out, m.renderToolbar(p, w))

	bodyH := h - 1
	if bodyH <= 0 {
		return out[0]
	}

	const gutterW = 7
	codeW := maxInt(1, w-gutterW)
	edBG := lipgloss.Color(p.EditorBG)
	gutterBG := lipgloss.Color(p.GutterBG)
	gutterFG := lipgloss.Color(p.GutterFG)

	for i := 0; i < bodyH; i++ {
		lineIdx := m.ScrollY + i
		if lineIdx >= len(m.Lines) {
			gutter := lipgloss.NewStyle().Background(gutterBG).Foreground(gutterFG).Render("    ~  ")
			blank := lipgloss.NewStyle().Background(edBG).Width(codeW).Render("")
			out = append(out, gutter+blank)
			continue
		}

		isCur := lineIdx == m.CursorRow
		numColor := gutterFG
		lineBG := p.EditorBG
		role, _ := diff.ClassifyConflictLine(m.Conflicts, lineIdx)
		switch role {
		case diff.RoleCurrentHeader:
			lineBG = p.ConflictCurrentHeaderBG
		case diff.RoleCurrentBody:
			lineBG = p.ConflictCurrentBG
		case diff.RoleBaseHeader:
			lineBG = p.ConflictBaseHeaderBG
		case diff.RoleBaseBody:
			lineBG = p.ConflictBaseBG
		case diff.RoleSeparator:
			lineBG = p.SidebarHoverBG
		case diff.RoleIncomingBody:
			lineBG = p.ConflictIncomingBG
		case diff.RoleIncomingHeader:
			lineBG = p.ConflictIncomingHeaderBG
		}
		if isCur {
			numColor = lipgloss.Color(p.EditorFG)
			if role == diff.RoleNone {
				lineBG = p.SidebarHoverBG
			}
		}

		gutterMark := " "
		switch role {
		case diff.RoleCurrentHeader, diff.RoleCurrentBody:
			gutterMark = "▌"
			numColor = lipgloss.Color(p.AccentGreen)
		case diff.RoleIncomingHeader, diff.RoleIncomingBody:
			gutterMark = "▌"
			numColor = lipgloss.Color(p.AccentBlue)
		case diff.RoleBaseHeader, diff.RoleBaseBody:
			gutterMark = "▌"
			numColor = lipgloss.Color(p.AccentAmber)
		}
		gutter := lipgloss.NewStyle().Background(gutterBG).Foreground(numColor).Bold(isCur || role != diff.RoleNone).
			Render(fmt.Sprintf("%s%4d  ", gutterMark, lineIdx+1))

		var codeStr string
		if role == diff.RoleCurrentHeader && !isCur {
			codeStr = m.renderConflictHeaderLine(p, m.Lines[lineIdx], codeW, lineBG)
		} else if isCur {
			codeStr = m.renderCursorLine(p, m.Lines[lineIdx], codeW, lineBG)
		} else {
			codeStr = m.Highlighter.RenderLine(
				m.RelPath, m.Lines[lineIdx], m.TabWidth, m.HScroll, codeW,
				lineBG, "", nil, "", nil, p.EditorFG,
			)
		}
		out = append(out, gutter+codeStr)
	}

	return strings.Join(out[:h], "\n")
}

func (m *Model) renderConflictHeaderLine(p theme.Palette, rawLine string, codeW int, lineBG string) string {
	const lens = "  [1:Current] [2:Incoming] [3:Both]"
	bg := lipgloss.Color(lineBG)
	hdrFG := lipgloss.Color(p.EditorFG)
	lensFG := lipgloss.Color(p.AccentBlue)

	hdrPart := rawLine
	if m.HScroll > 0 {
		r := []rune(hdrPart)
		if m.HScroll < len(r) {
			hdrPart = string(r[m.HScroll:])
		} else {
			hdrPart = ""
		}
	}
	hdrLen := len([]rune(hdrPart))
	lensLen := len([]rune(lens))
	if hdrLen+lensLen > codeW {
		full := truncateRunes(hdrPart+lens, codeW)
		pad := maxInt(0, codeW-len([]rune(full)))
		return lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Render(full + strings.Repeat(" ", pad))
	}
	pad := codeW - hdrLen - lensLen
	return lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Render(hdrPart) +
		lipgloss.NewStyle().Background(bg).Foreground(lensFG).Bold(true).Render(lens) +
		lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad))
}

func (m *Model) renderCursorLine(p theme.Palette, rawLine string, codeW int, lineBG string) string {
	// Render active line with a crisp VS Code block cursor at CursorCol.
	runes := []rune(rawLine)
	visCol := m.visualCol(m.CursorRow, m.CursorCol)

	// Expand tabs to spaces so cursor placement matches rendered columns accurately.
	var expanded []rune
	col := 0
	for _, r := range runes {
		if r == '\t' {
			sp := m.TabWidth - (col % m.TabWidth)
			for k := 0; k < sp; k++ {
				expanded = append(expanded, ' ')
			}
			col += sp
		} else {
			expanded = append(expanded, r)
			col++
		}
	}

	var sb strings.Builder
	baseSt := lipgloss.NewStyle().Background(lipgloss.Color(lineBG)).Foreground(lipgloss.Color(p.EditorFG))
	curSt := lipgloss.NewStyle().Background(lipgloss.Color(p.AccentBlue)).Foreground(lipgloss.Color("#ffffff")).Bold(true)

	for x := 0; x < codeW; x++ {
		idx := m.HScroll + x
		ch := " "
		if idx < len(expanded) {
			ch = string(expanded[idx])
		}
		if idx == visCol {
			sb.WriteString(curSt.Render(ch))
		} else {
			sb.WriteString(baseSt.Render(ch))
		}
	}
	return sb.String()
}

func (m *Model) renderToolbar(p theme.Palette, w int) string {
	bg := lipgloss.Color(p.BreadcrumbBG)
	fg := lipgloss.Color(p.BreadcrumbFG)
	accent := lipgloss.Color(p.AccentBlue)

	crumbs := strings.ReplaceAll(m.RelPath, "/", " › ")
	if m.RepoLabel != "" {
		crumbs = m.RepoLabel + " › " + crumbs
	}
	dirtyMark := ""
	if m.Dirty {
		dirtyMark = " ● Modified"
	}
	conflictMark := ""
	toolbar := " [Ctrl+S Save] [Ctrl+Z Undo] [Esc Back to Diff] "
	if n := len(m.Conflicts); n > 0 {
		if n == 1 {
			conflictMark = " ⚡ 1 conflict"
		} else {
			conflictMark = fmt.Sprintf(" ⚡ %d conflicts", n)
		}
		toolbar = " [Alt+1 Cur] [Alt+2 Inc] [Alt+3 Both] [F7 Next] [Ctrl+S Save] [Esc] "
	}

	avail := maxInt(8, w-len([]rune(toolbar))-len([]rune(dirtyMark))-len([]rune(conflictMark))-2)
	left := " ✎ " + truncateRunes(crumbs, avail)
	gap := maxInt(1, w-len([]rune(left))-len([]rune(dirtyMark))-len([]rune(conflictMark))-len([]rune(toolbar)))

	leftStyled := lipgloss.NewStyle().Background(bg).Foreground(fg).Render(left) +
		lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(p.AccentRed)).Bold(true).Render(conflictMark) +
		lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(p.AccentAmber)).Bold(true).Render(dirtyMark) +
		lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gap))
	rightStyled := lipgloss.NewStyle().Background(bg).Foreground(accent).Bold(true).Render(toolbar)
	return leftStyled + rightStyled
}

func leadingIndent(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[:i]
}

func truncateRunes(s string, maxCols int) string {
	r := []rune(s)
	if len(r) <= maxCols {
		return s
	}
	if maxCols <= 1 {
		return string(r[:maxCols])
	}
	return string(r[:maxCols-1]) + "…"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
