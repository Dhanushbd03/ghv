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
func (m *Model) ClickAt(relX, relY int) {
	row := m.ScrollY + relY
	if row < 0 {
		row = 0
	}
	if row >= len(m.Lines) {
		row = maxInt(0, len(m.Lines)-1)
	}
	m.CursorRow = row

	const gutterW = 7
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
		if isCur {
			numColor = lipgloss.Color(p.EditorFG)
			lineBG = p.SidebarHoverBG
		}

		gutter := lipgloss.NewStyle().Background(gutterBG).Foreground(numColor).Bold(isCur).
			Render(fmt.Sprintf(" %4d  ", lineIdx+1))

		var codeStr string
		if isCur {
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

	toolbar := " [Ctrl+S Save] [Ctrl+Z Undo] [Esc Back to Diff] "
	avail := maxInt(8, w-len([]rune(toolbar))-len([]rune(dirtyMark))-2)
	left := " ✎ " + truncateRunes(crumbs, avail)
	gap := maxInt(1, w-len([]rune(left))-len([]rune(dirtyMark))-len([]rune(toolbar)))

	leftStyled := lipgloss.NewStyle().Background(bg).Foreground(fg).Render(left) +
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
