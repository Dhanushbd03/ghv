package diffeditor

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/diff"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
)

// ComposerMode describes what the inline comment composer is doing.
type ComposerMode int

const (
	ComposerNone ComposerMode = iota
	ComposerNewThread
	ComposerReply
)

// FindHit records a search match inside the active VirtualDocument.
type FindHit struct {
	RowIdx int
	Side   model.DiffSide
	Start  int
	End    int
}

// Model is the VS Code-grade virtualized Diff Editor.
type Model struct {
	Path             string
	Section          string // e.g. "Staged Changes" or "Changes" for local git
	RepoLabel        string
	Status           model.FileStatus
	Viewed           bool
	IsGitHub         bool
	SplitMode        bool
	SplitRatio       float64 // 0.5 default, draggable
	IgnoreWhitespace bool
	TabWidth         int

	FileDiff         model.FileDiff
	Threads          []model.ReviewThread
	CollapsedThreads map[string]bool
	ExpandedLines    map[int][]model.DiffLine
	Doc              *diff.VirtualDocument
	Highlighter      *diff.Highlighter

	ScrollY      int
	HScroll      int
	CursorRow    int // Active virtual row index
	HoverRow     int // Row under mouse cursor (-1 if none)
	DragStartRow int // For drag-range line comments (-1 if not dragging)
	DragEndRow   int

	// Inline Comment Composer
	Composer       ComposerMode
	ComposerRow    int
	ComposerSide   model.DiffSide
	ComposerStart  int // Start line number (0 for single-line)
	ComposerLine   int // End/target line number
	ReplyThreadID  string
	ComposerInput  textarea.Model

	// Floating Top-Right Find Widget (Ctrl+F)
	FindOpen       bool
	FindCaseSens   bool
	FindInput      textinput.Model
	FindHits       []FindHit
	FindCurrentIdx int
}

// New creates a new Diff Editor model.
func New(hl *diff.Highlighter, splitMode bool, tabWidth int) *Model {
	ta := textarea.New()
	ta.Placeholder = "Write a review comment… (Ctrl+S: Review Comment, Alt+S: Single Comment, Esc: Cancel)"
	ta.SetHeight(3)
	ta.CharLimit = 4000

	fi := textinput.New()
	fi.Placeholder = "Find"
	fi.CharLimit = 120

	return &Model{
		SplitMode:        splitMode,
		SplitRatio:       0.5,
		TabWidth:         tabWidth,
		Highlighter:      hl,
		CollapsedThreads: make(map[string]bool),
		ExpandedLines:    make(map[int][]model.DiffLine),
		HoverRow:         -1,
		DragStartRow:     -1,
		DragEndRow:       -1,
		ComposerInput:    ta,
		FindInput:        fi,
	}
}

// SetFile loads a new file's parsed diff and review threads into the editor.
func (m *Model) SetFile(repoLabel string, entry model.FileEntry, patch string, threads []model.ReviewThread, isGitHub bool) {
	m.RepoLabel = repoLabel
	m.Path = entry.Path
	m.Section = entry.Section
	m.Status = entry.Status
	m.Viewed = entry.Viewed
	m.IsGitHub = isGitHub
	m.FileDiff = diff.ParseSingleFilePatch(entry.Path, entry.Status, patch)
	m.Threads = threads
	m.ExpandedLines = make(map[int][]model.DiffLine)
	m.ScrollY = 0
	m.HScroll = 0
	m.CursorRow = 0
	m.HoverRow = -1
	m.Composer = ComposerNone
	m.RebuildDoc()
	if m.FindOpen {
		m.RecomputeFind()
	}
}

// UpdateThreads refreshes review threads while preserving scroll position.
func (m *Model) UpdateThreads(threads []model.ReviewThread) {
	m.Threads = threads
	m.RebuildDoc()
}

// RebuildDoc compiles the VirtualDocument from current settings.
func (m *Model) RebuildDoc() {
	m.Doc = diff.BuildVirtualDocument(
		m.FileDiff,
		m.Threads,
		m.SplitMode,
		m.IgnoreWhitespace,
		m.CollapsedThreads,
		m.ExpandedLines,
	)
	if m.CursorRow >= len(m.Doc.Rows) {
		m.CursorRow = maxInt(0, len(m.Doc.Rows)-1)
	}
	if m.ScrollY >= len(m.Doc.Rows) {
		m.ScrollY = maxInt(0, len(m.Doc.Rows)-1)
	}
}

// Scroll adjusts vertical scroll clamped to document bounds.
func (m *Model) Scroll(delta, viewH int) {
	if m.Doc == nil || len(m.Doc.Rows) == 0 {
		return
	}
	m.ScrollY += delta
	maxScroll := maxInt(0, len(m.Doc.Rows)-viewH)
	if m.ScrollY < 0 {
		m.ScrollY = 0
	}
	if m.ScrollY > maxScroll {
		m.ScrollY = maxScroll
	}
}

// MoveCursor moves the active line cursor and keeps it in view.
func (m *Model) MoveCursor(delta, viewH int) {
	if m.Doc == nil || len(m.Doc.Rows) == 0 {
		return
	}
	m.CursorRow += delta
	if m.CursorRow < 0 {
		m.CursorRow = 0
	}
	if m.CursorRow >= len(m.Doc.Rows) {
		m.CursorRow = len(m.Doc.Rows) - 1
	}
	m.EnsureCursorVisible(viewH)
}

func (m *Model) EnsureCursorVisible(viewH int) {
	if viewH <= 0 {
		return
	}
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

// JumpNextChange jumps to the next change hunk (F7 / Alt+Down).
func (m *Model) JumpNextChange(viewH int) {
	if m.Doc == nil {
		return
	}
	m.CursorRow = m.Doc.NextChangeRow(m.CursorRow)
	m.ScrollY = maxInt(0, m.CursorRow-viewH/4)
}

// JumpPrevChange jumps to the previous change hunk (Shift+F7 / Alt+Up).
func (m *Model) JumpPrevChange(viewH int) {
	if m.Doc == nil {
		return
	}
	m.CursorRow = m.Doc.PrevChangeRow(m.CursorRow)
	m.ScrollY = maxInt(0, m.CursorRow-viewH/4)
}

// JumpToLine scrolls to the virtual row matching a target file line number.
func (m *Model) JumpToLine(lineNum int, viewH int) {
	if m.Doc == nil {
		return
	}
	for i, row := range m.Doc.Rows {
		if row.Kind != diff.RowCode {
			continue
		}
		if (m.SplitMode && (row.Split.Right.NewNum == lineNum || row.Split.Left.OldNum == lineNum)) ||
			(!m.SplitMode && (row.Unified.NewNum == lineNum || row.Unified.OldNum == lineNum)) {
			m.CursorRow = i
			m.ScrollY = maxInt(0, i-viewH/3)
			return
		}
	}
}

// OpenCommentAtRow opens the inline composer at virtual rowIdx (supporting single-line or range).
func (m *Model) OpenCommentAtRow(rowIdx, rangeStartRow int) bool {
	if !m.IsGitHub || m.Doc == nil || rowIdx < 0 || rowIdx >= len(m.Doc.Rows) {
		return false
	}
	row := m.Doc.Rows[rowIdx]
	if row.Kind != diff.RowCode {
		return false
	}
	side, lineNum := extractLineRef(row, m.SplitMode)
	if lineNum <= 0 {
		return false
	}
	startLine := 0
	if rangeStartRow >= 0 && rangeStartRow != rowIdx && rangeStartRow < len(m.Doc.Rows) {
		s2, l2 := extractLineRef(m.Doc.Rows[rangeStartRow], m.SplitMode)
		if s2 == side && l2 > 0 {
			if l2 < lineNum {
				startLine = l2
			} else {
				startLine = lineNum
				lineNum = l2
			}
		}
	}
	m.Composer = ComposerNewThread
	m.ComposerRow = rowIdx
	m.ComposerSide = side
	m.ComposerStart = startLine
	m.ComposerLine = lineNum
	m.ReplyThreadID = ""
	m.ComposerInput.Reset()
	m.ComposerInput.Focus()
	return true
}

// OpenReply opens the inline composer to reply to an existing review thread.
func (m *Model) OpenReply(threadID string, rowIdx int) {
	m.Composer = ComposerReply
	m.ComposerRow = rowIdx
	m.ReplyThreadID = threadID
	m.ComposerInput.Reset()
	m.ComposerInput.Focus()
}

// CloseComposer dismisses the active inline composer.
func (m *Model) CloseComposer() {
	m.Composer = ComposerNone
	m.ComposerInput.Blur()
}

// RecomputeFind updates all search matches in the active diff.
func (m *Model) RecomputeFind() {
	m.FindHits = nil
	m.FindCurrentIdx = 0
	if m.Doc == nil {
		return
	}
	q := m.FindInput.Value()
	if q == "" {
		return
	}
	qCmp := q
	if !m.FindCaseSens {
		qCmp = strings.ToLower(q)
	}

	searchLine := func(rowIdx int, side model.DiffSide, content string) {
		hay := content
		if !m.FindCaseSens {
			hay = strings.ToLower(content)
		}
		offset := 0
		for {
			idx := strings.Index(hay[offset:], qCmp)
			if idx < 0 {
				break
			}
			start := offset + idx
			m.FindHits = append(m.FindHits, FindHit{
				RowIdx: rowIdx,
				Side:   side,
				Start:  start,
				End:    start + len(q),
			})
			offset = start + len(q)
			if offset >= len(hay) {
				break
			}
		}
	}

	for i, row := range m.Doc.Rows {
		if row.Kind != diff.RowCode {
			continue
		}
		if m.SplitMode {
			if row.Split.Left.Kind != model.LineFiller {
				searchLine(i, model.SideLeft, row.Split.Left.Content)
			}
			if row.Split.Right.Kind != model.LineFiller {
				searchLine(i, model.SideRight, row.Split.Right.Content)
			}
		} else {
			side := model.SideRight
			if row.Unified.Kind == model.LineRemoved {
				side = model.SideLeft
			}
			searchLine(i, side, row.Unified.Content)
		}
	}
}

// NextFindHit jumps to the next search hit.
func (m *Model) NextFindHit(delta, viewH int) {
	if len(m.FindHits) == 0 {
		return
	}
	m.FindCurrentIdx = (m.FindCurrentIdx + delta + len(m.FindHits)) % len(m.FindHits)
	hit := m.FindHits[m.FindCurrentIdx]
	m.CursorRow = hit.RowIdx
	m.EnsureCursorVisible(viewH)
}

// CurrentLineCol returns the active file line number for the VS Code Status Bar.
func (m *Model) CurrentLineCol() (int, int) {
	if m.Doc == nil || m.CursorRow < 0 || m.CursorRow >= len(m.Doc.Rows) {
		return 1, 1
	}
	_, ln := extractLineRef(m.Doc.Rows[m.CursorRow], m.SplitMode)
	if ln <= 0 {
		ln = 1
	}
	return ln, m.HScroll + 1
}

// Render renders Breadcrumbs + Toolbar + Virtualized Diff + Overview Ruler + Floating Find Widget.
func (m *Model) Render(p theme.Palette, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if m.Path == "" {
		return renderEmptyEditor(p, w, h)
	}

	var lines []string
	// Row 0: Breadcrumbs + VS Code Editor Action Toolbar
	lines = append(lines, m.renderBreadcrumbBar(p, w))

	bodyH := h - 1
	if bodyH <= 0 {
		return strings.Join(lines, "\n")
	}

	if m.FileDiff.IsBinary {
		msg := lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Foreground(lipgloss.Color(p.MutedFG)).
			Width(w).Height(bodyH).Align(lipgloss.Center, lipgloss.Center).
			Render("Binary file not shown in text diff")
		return lines[0] + "\n" + msg
	}

	// Reserve rightmost 2 columns for the interactive VS Code Overview Ruler scrollbar.
	rulerW := 2
	codeAreaW := w - rulerW
	if codeAreaW < 20 {
		rulerW = 0
		codeAreaW = w
	}

	// Build search spans map for visible window only.
	searchSpans := make(map[string][]diff.HighlightSpan)
	if m.FindOpen && len(m.FindHits) > 0 {
		for _, hit := range m.FindHits {
			if hit.RowIdx >= m.ScrollY && hit.RowIdx < m.ScrollY+bodyH {
				k := fmt.Sprintf("%d:%s", hit.RowIdx, hit.Side)
				searchSpans[k] = append(searchSpans[k], diff.HighlightSpan{Start: hit.Start, End: hit.End})
			}
		}
	}

	ruler := diff.ComputeOverviewRuler(m.Doc, m.ScrollY, bodyH, bodyH)

	// Render visible rows (interleaving inline composer if open).
	edBG := lipgloss.Color(p.EditorBG)
	renderedRows := make([]string, 0, bodyH)

	for i := 0; len(renderedRows) < bodyH; i++ {
		rowIdx := m.ScrollY + i
		if m.Doc == nil || rowIdx >= len(m.Doc.Rows) {
			renderedRows = append(renderedRows, lipgloss.NewStyle().Background(edBG).Width(codeAreaW).Render(""))
			continue
		}
		row := m.Doc.Rows[rowIdx]
		isSelected := rowIdx == m.CursorRow
		isHovered := rowIdx == m.HoverRow
		inDragRange := m.DragStartRow >= 0 && m.DragEndRow >= 0 &&
			rowIdx >= minInt(m.DragStartRow, m.DragEndRow) &&
			rowIdx <= maxInt(m.DragStartRow, m.DragEndRow)

		renderedRows = append(renderedRows, m.renderVirtualRow(
			p, row, rowIdx, codeAreaW, isSelected || inDragRange, isHovered, searchSpans,
		))

		// If inline composer is anchored right after this row, inject composer card rows.
		if m.Composer != ComposerNone && m.ComposerRow == rowIdx && len(renderedRows) < bodyH {
			compLines := m.renderComposerCard(p, codeAreaW)
			for _, cl := range compLines {
				if len(renderedRows) >= bodyH {
					break
				}
				renderedRows = append(renderedRows, cl)
			}
		}
	}

	// Overlay Floating Top-Right Find Widget (Ctrl+F) on top of first 2 body rows if open.
	if m.FindOpen && codeAreaW >= 36 && len(renderedRows) >= 2 {
		fw := m.renderFindWidget(p)
		fwW := lipgloss.Width(fw)
		if fwW < codeAreaW {
			renderedRows[0] = lipgloss.NewStyle().Background(edBG).Width(codeAreaW-fwW).Render("") + fw
		}
	}

	// Stitch Overview Ruler scrollbar onto the right edge of every body row.
	for i := 0; i < bodyH; i++ {
		if rulerW > 0 {
			lines = append(lines, renderedRows[i]+renderRulerCell(p, ruler, i))
		} else {
			lines = append(lines, renderedRows[i])
		}
	}

	return strings.Join(lines[:h], "\n")
}

func (m *Model) renderBreadcrumbBar(p theme.Palette, w int) string {
	bg := lipgloss.Color(p.BreadcrumbBG)
	fg := lipgloss.Color(p.BreadcrumbFG)
	accent := lipgloss.Color(p.AccentBlue)

	crumbs := strings.ReplaceAll(m.Path, "/", " › ")
	if m.RepoLabel != "" {
		crumbs = m.RepoLabel + " › " + crumbs
	}

	// Right-aligned VS Code editor toolbar: [◫] [↑] [↓] [␣] [✓]
	modeBtn := "[◫ Split]"
	if !m.SplitMode {
		modeBtn = "[☰ Inline]"
	}
	wsBtn := "[␣]"
	if m.IgnoreWhitespace {
		wsBtn = "[␣✓]"
	}
	viewedBtn := ""
	if m.IsGitHub {
		if m.Viewed {
			viewedBtn = " [✓ Viewed]"
		} else {
			viewedBtn = " [ ] Viewed"
		}
	} else {
		editBtn := " [✎ Edit]"
		stageBtn := ""
		switch m.Section {
		case "Staged Changes":
			stageBtn = " [- Unstage]"
		case "Changes":
			stageBtn = " [+ Stage]"
		}
		viewedBtn = editBtn + stageBtn
	}
	toolbar := fmt.Sprintf("%s [↑][↓] %s%s ", modeBtn, wsBtn, viewedBtn)

	avail := w - len([]rune(toolbar)) - 2
	if avail < 6 {
		avail = 6
	}
	leftText := " " + truncateRunes(crumbs, avail)
	gap := w - len([]rune(leftText)) - len([]rune(toolbar))
	if gap < 1 {
		gap = 1
	}

	leftStyled := lipgloss.NewStyle().Background(bg).Foreground(fg).Render(leftText + strings.Repeat(" ", gap))
	rightStyled := lipgloss.NewStyle().Background(bg).Foreground(accent).Render(toolbar)
	return leftStyled + rightStyled
}

func (m *Model) renderVirtualRow(
	p theme.Palette,
	row diff.VirtualRow,
	rowIdx int,
	w int,
	selected bool,
	hovered bool,
	searchSpans map[string][]diff.HighlightSpan,
) string {
	switch row.Kind {
	case diff.RowUnchangedBar:
		lbl := fmt.Sprintf(" ⇕ %d unchanged lines   [▲ +20]  [All]   %s ", row.HiddenLines, strings.TrimSpace(row.HunkHeader))
		if row.HiddenLines == 0 {
			lbl = fmt.Sprintf(" %s ", strings.TrimSpace(row.HunkHeader))
		}
		bg := lipgloss.Color(p.UnchangedBarBG)
		fg := lipgloss.Color(p.UnchangedBarFG)
		if selected {
			bg = lipgloss.Color(p.LineSelectBG)
		}
		return lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(selected).Width(w).Render(truncateRunes(lbl, w))

	case diff.RowThreadHeader:
		badge := ""
		if row.IsPending {
			badge = " [PENDING]"
		} else if row.IsResolved {
			badge = " [RESOLVED]"
		} else if row.Thread != nil && row.Thread.IsOutdated {
			badge = " [OUTDATED]"
		}
		author := "reviewer"
		if row.Thread != nil && len(row.Thread.Comments) > 0 {
			author = "@" + row.Thread.Comments[0].Author
		}
		hdr := fmt.Sprintf(" ╭─ 💬 %s (L%d)%s ", author, row.ThreadLine, badge)
		fillLen := maxInt(0, w-len([]rune(hdr))-2)
		line := hdr + strings.Repeat("─", fillLen) + "╮ "
		return lipgloss.NewStyle().Background(lipgloss.Color(p.CommentCardBG)).Foreground(lipgloss.Color(p.CommentAuthorFG)).Bold(true).Width(w).Render(truncateRunes(line, w))

	case diff.RowThreadBody:
		body := " │ " + truncateRunes(strings.ReplaceAll(row.BodyLine, "\n", " "), maxInt(1, w-5))
		pad := maxInt(0, w-len([]rune(body))-2)
		line := body + strings.Repeat(" ", pad) + "│ "
		return lipgloss.NewStyle().Background(lipgloss.Color(p.CommentCardBG)).Foreground(lipgloss.Color(p.EditorFG)).Width(w).Render(truncateRunes(line, w))

	case diff.RowThreadFooter:
		resLbl := "[Resolve]"
		if row.IsResolved {
			resLbl = "[Unresolve]"
		}
		foot := fmt.Sprintf(" ╰─ [Reply (r)]  %s  [Collapse (c)] ", resLbl)
		fillLen := maxInt(0, w-len([]rune(foot))-2)
		line := foot + strings.Repeat("─", fillLen) + "╯ "
		return lipgloss.NewStyle().Background(lipgloss.Color(p.CommentCardBG)).Foreground(lipgloss.Color(p.CommentBorder)).Width(w).Render(truncateRunes(line, w))

	default: // RowCode
		if m.SplitMode {
			return m.renderSplitCodeRow(p, row, rowIdx, w, selected, hovered, searchSpans)
		}
		return m.renderUnifiedCodeRow(p, row, rowIdx, w, selected, hovered, searchSpans)
	}
}

func (m *Model) renderSplitCodeRow(
	p theme.Palette,
	row diff.VirtualRow,
	rowIdx int,
	w int,
	selected bool,
	hovered bool,
	searchSpans map[string][]diff.HighlightSpan,
) string {
	// Split width using draggable SplitRatio (default 0.5) with 1-col center divider.
	leftW := int(float64(w-1) * m.SplitRatio)
	if leftW < 12 {
		leftW = 12
	}
	rightW := w - 1 - leftW
	if rightW < 12 {
		rightW = 12
		leftW = maxInt(10, w-1-rightW)
	}

	leftPane := m.renderHalfPane(p, row.Split.Left, row.Split.LeftSpans, searchSpans[fmt.Sprintf("%d:%s", rowIdx, model.SideLeft)], leftW, selected, hovered, false)
	rightPane := m.renderHalfPane(p, row.Split.Right, row.Split.RightSpans, searchSpans[fmt.Sprintf("%d:%s", rowIdx, model.SideRight)], rightW, selected, hovered, true)
	div := lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Foreground(lipgloss.Color(p.SidebarBorder)).Render("│")
	return leftPane + div + rightPane
}

func (m *Model) renderHalfPane(
	p theme.Palette,
	ln model.DiffLine,
	intraSpans []diff.HighlightSpan,
	sSpans []diff.HighlightSpan,
	w int,
	selected bool,
	hovered bool,
	showAddBtn bool,
) string {
	if ln.Kind == model.LineFiller {
		// VS Code diagonal-hatch filler line!
		hatch := strings.Repeat("╱", w)
		return lipgloss.NewStyle().Background(lipgloss.Color(p.FillerBG)).Foreground(lipgloss.Color(p.FillerFG)).Width(w).Render(hatch)
	}

	const gutterW = 7 // [+] + 4-digit line num + sign
	codeW := maxInt(1, w-gutterW)

	baseBG := p.EditorBG
	intraBG := ""
	sign := " "
	signFG := p.GutterFG
	switch ln.Kind {
	case model.LineAdded:
		baseBG = p.AddLineBG
		intraBG = p.AddIntraBG
		sign = "+"
		signFG = p.AddSignFG
	case model.LineRemoved:
		baseBG = p.DelLineBG
		intraBG = p.DelIntraBG
		sign = "-"
		signFG = p.DelSignFG
	}
	if selected {
		baseBG = p.LineSelectBG
	}

	num := ln.NewNum
	if num == 0 {
		num = ln.OldNum
	}
	numStr := "    "
	if num > 0 {
		numStr = fmt.Sprintf("%4d", num)
	}

	// Hover / selected '+' gutter button in GitHub PR mode (exact VS Code UX!)
	plusPrefix := " "
	plusStyle := lipgloss.NewStyle().Background(lipgloss.Color(p.GutterBG)).Foreground(lipgloss.Color(p.GutterFG))
	if m.IsGitHub && showAddBtn && (hovered || selected) && num > 0 {
		plusPrefix = "+"
		plusStyle = lipgloss.NewStyle().Background(lipgloss.Color(p.GutterHover)).Foreground(lipgloss.Color("#ffffff")).Bold(true)
	}

	gutter := plusStyle.Render(plusPrefix) +
		lipgloss.NewStyle().Background(lipgloss.Color(p.GutterBG)).Foreground(lipgloss.Color(p.GutterFG)).Render(numStr+" ") +
		lipgloss.NewStyle().Background(lipgloss.Color(baseBG)).Foreground(lipgloss.Color(signFG)).Bold(sign != " ").Render(sign)

	code := m.Highlighter.RenderLine(
		m.Path, ln.Content, m.TabWidth, m.HScroll, codeW,
		baseBG, intraBG, intraSpans, p.SearchMatchBG, sSpans, p.EditorFG,
	)
	return gutter + code
}

func (m *Model) renderUnifiedCodeRow(
	p theme.Palette,
	row diff.VirtualRow,
	rowIdx int,
	w int,
	selected bool,
	hovered bool,
	searchSpans map[string][]diff.HighlightSpan,
) string {
	ln := row.Unified
	const gutterW = 12 // [+] + old4 + sp + new4 + sp + sign
	codeW := maxInt(1, w-gutterW)

	baseBG := p.EditorBG
	sign := " "
	signFG := p.GutterFG
	side := model.SideRight
	switch ln.Kind {
	case model.LineAdded:
		baseBG = p.AddLineBG
		sign = "+"
		signFG = p.AddSignFG
	case model.LineRemoved:
		baseBG = p.DelLineBG
		sign = "-"
		signFG = p.DelSignFG
		side = model.SideLeft
	}
	if selected {
		baseBG = p.LineSelectBG
	}

	oldStr := "    "
	if ln.OldNum > 0 {
		oldStr = fmt.Sprintf("%4d", ln.OldNum)
	}
	newStr := "    "
	if ln.NewNum > 0 {
		newStr = fmt.Sprintf("%4d", ln.NewNum)
	}

	plusPrefix := " "
	plusStyle := lipgloss.NewStyle().Background(lipgloss.Color(p.GutterBG)).Foreground(lipgloss.Color(p.GutterFG))
	if m.IsGitHub && (hovered || selected) && (ln.NewNum > 0 || ln.OldNum > 0) {
		plusPrefix = "+"
		plusStyle = lipgloss.NewStyle().Background(lipgloss.Color(p.GutterHover)).Foreground(lipgloss.Color("#ffffff")).Bold(true)
	}

	gutter := plusStyle.Render(plusPrefix) +
		lipgloss.NewStyle().Background(lipgloss.Color(p.GutterBG)).Foreground(lipgloss.Color(p.GutterFG)).Render(oldStr+" "+newStr+" ") +
		lipgloss.NewStyle().Background(lipgloss.Color(baseBG)).Foreground(lipgloss.Color(signFG)).Bold(sign != " ").Render(sign)

	code := m.Highlighter.RenderLine(
		m.Path, ln.Content, m.TabWidth, m.HScroll, codeW,
		baseBG, "", nil, p.SearchMatchBG, searchSpans[fmt.Sprintf("%d:%s", rowIdx, side)], p.EditorFG,
	)
	return gutter + code
}

func (m *Model) renderComposerCard(p theme.Palette, w int) []string {
	m.ComposerInput.SetWidth(maxInt(20, w-8))
	title := fmt.Sprintf(" 💬 New Comment on L%d (%s) ", m.ComposerLine, m.ComposerSide)
	if m.ComposerStart > 0 && m.ComposerStart != m.ComposerLine {
		title = fmt.Sprintf(" 💬 New Comment on L%d–L%d (%s) ", m.ComposerStart, m.ComposerLine, m.ComposerSide)
	}
	if m.Composer == ComposerReply {
		title = " 💬 Reply to Thread "
	}

	cardBG := lipgloss.Color(p.CommentCardBG)
	borderFG := lipgloss.Color(p.AccentBlue)
	hdr := lipgloss.NewStyle().Background(cardBG).Foreground(borderFG).Bold(true).Width(w).Render(" ╭─" + title)
	bodyLines := strings.Split(m.ComposerInput.View(), "\n")
	out := []string{hdr}
	for _, bl := range bodyLines {
		out = append(out, lipgloss.NewStyle().Background(cardBG).Width(w).Render(" │ "+bl))
	}
	footer := " ╰─ [Ctrl+S: Add Review Comment (Pending)]  [Alt+S: Single Comment]  [Esc: Cancel]"
	if m.Composer == ComposerReply {
		footer = " ╰─ [Ctrl+S: Post Reply]  [Esc: Cancel]"
	}
	out = append(out, lipgloss.NewStyle().Background(cardBG).Foreground(lipgloss.Color(p.AccentGreen)).Width(w).Render(truncateRunes(footer, w)))
	return out
}

func (m *Model) renderFindWidget(p theme.Palette) string {
	m.FindInput.Width = 18
	count := "No results"
	if len(m.FindHits) > 0 {
		count = fmt.Sprintf("%d of %d", m.FindCurrentIdx+1, len(m.FindHits))
	}
	caseBtn := "Aa"
	if m.FindCaseSens {
		caseBtn = "[Aa]"
	}
	content := fmt.Sprintf(" %s │ %s │ %s ↑ ↓ × ", m.FindInput.View(), count, caseBtn)
	return lipgloss.NewStyle().
		Background(lipgloss.Color(p.OverlayBG)).
		Foreground(lipgloss.Color(p.EditorFG)).
		Border(lipgloss.NormalBorder(), false, false, true, true).
		BorderForeground(lipgloss.Color(p.OverlayBorder)).
		Render(content)
}

func renderRulerCell(p theme.Palette, ruler diff.OverviewRuler, y int) string {
	if y < 0 || y >= len(ruler.Marks) {
		return lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Render("  ")
	}
	inThumb := y >= ruler.ThumbStart && y <= ruler.ThumbEnd
	bg := lipgloss.Color(p.EditorBG)
	if inThumb {
		bg = lipgloss.Color(p.SidebarBorder)
	}
	mark := ruler.Marks[y]
	ch := "  "
	fg := lipgloss.Color(p.MutedFG)
	switch mark {
	case diff.RulerAdded:
		ch = "▐ "
		fg = lipgloss.Color(p.AccentGreen)
	case diff.RulerRemoved:
		ch = "▐ "
		fg = lipgloss.Color(p.AccentRed)
	case diff.RulerModified:
		ch = "▐ "
		fg = lipgloss.Color(p.AccentAmber)
	case diff.RulerComment:
		ch = "◆ "
		fg = lipgloss.Color(p.AccentBlue)
	}
	return lipgloss.NewStyle().Background(bg).Foreground(fg).Render(ch)
}

func renderEmptyEditor(p theme.Palette, w, h int) string {
	msg := strings.Join([]string{
		"ghv — VS Code-Grade Terminal Diff Viewer",
		"",
		"Select a file from the sidebar or press Ctrl+P to Quick Open",
		"F1 / Ctrl+Shift+P: Command Palette   •   Ctrl+B: Toggle Sidebar   •   ?: Help",
	}, "\n")
	return lipgloss.NewStyle().
		Background(lipgloss.Color(p.EditorBG)).
		Foreground(lipgloss.Color(p.MutedFG)).
		Width(w).Height(h).
		Align(lipgloss.Center, lipgloss.Center).
		Render(msg)
}

func extractLineRef(row diff.VirtualRow, splitMode bool) (model.DiffSide, int) {
	if row.Kind != diff.RowCode {
		return model.SideRight, 0
	}
	if splitMode {
		if row.Split.Right.NewNum > 0 {
			return model.SideRight, row.Split.Right.NewNum
		}
		if row.Split.Left.OldNum > 0 {
			return model.SideLeft, row.Split.Left.OldNum
		}
		return model.SideRight, 0
	}
	if row.Unified.Kind == model.LineRemoved && row.Unified.OldNum > 0 {
		return model.SideLeft, row.Unified.OldNum
	}
	if row.Unified.NewNum > 0 {
		return model.SideRight, row.Unified.NewNum
	}
	return model.SideLeft, row.Unified.OldNum
}

func truncateRunes(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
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
