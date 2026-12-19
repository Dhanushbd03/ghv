package sidebar

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
)

// PRExplorerRow is a flattened row in the VS Code Pull Requests sidebar.
type PRExplorerRow struct {
	IsCategory bool
	Category   string
	Expanded   bool
	Count      int
	PR         *model.PRSummary
}

// PRExplorer implements VS Code's GitHub Pull Requests sidebar sections.
type PRExplorer struct {
	Categories  []model.PRCategory
	Collapsed   map[string]bool
	Rows        []PRExplorerRow
	SelectedIdx int
	ScrollY     int
	Loading     bool
	ErrMsg      string
}

func NewPRExplorer() *PRExplorer {
	return &PRExplorer{
		Collapsed: make(map[string]bool),
	}
}

func (pe *PRExplorer) SetCategories(cats []model.PRCategory) {
	pe.Categories = cats
	pe.Loading = false
	pe.ErrMsg = ""
	pe.Rebuild()
}

func (pe *PRExplorer) Rebuild() {
	var rows []PRExplorerRow
	for _, cat := range pe.Categories {
		exp := !pe.Collapsed[cat.Name]
		rows = append(rows, PRExplorerRow{
			IsCategory: true,
			Category:   cat.Name,
			Expanded:   exp,
			Count:      len(cat.Items),
		})
		if exp {
			for i := range cat.Items {
				pr := cat.Items[i]
				rows = append(rows, PRExplorerRow{
					IsCategory: false,
					Category:   cat.Name,
					PR:         &pr,
				})
			}
		}
	}
	pe.Rows = rows
	if pe.SelectedIdx >= len(pe.Rows) {
		pe.SelectedIdx = len(pe.Rows) - 1
	}
	if pe.SelectedIdx < 0 {
		pe.SelectedIdx = 0
	}
}

func (pe *PRExplorer) Move(delta, viewH int) {
	if len(pe.Rows) == 0 {
		return
	}
	pe.SelectedIdx += delta
	if pe.SelectedIdx < 0 {
		pe.SelectedIdx = 0
	}
	if pe.SelectedIdx >= len(pe.Rows) {
		pe.SelectedIdx = len(pe.Rows) - 1
	}
	if pe.SelectedIdx < pe.ScrollY {
		pe.ScrollY = pe.SelectedIdx
	}
	if viewH > 0 && pe.SelectedIdx >= pe.ScrollY+viewH {
		pe.ScrollY = pe.SelectedIdx - viewH + 1
	}
}

func (pe *PRExplorer) SelectedRow() (PRExplorerRow, bool) {
	if pe.SelectedIdx < 0 || pe.SelectedIdx >= len(pe.Rows) {
		return PRExplorerRow{}, false
	}
	return pe.Rows[pe.SelectedIdx], true
}

func (pe *PRExplorer) Render(p theme.Palette, w, h int, focused bool) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.SidebarBG)
	fg := lipgloss.Color(p.SidebarFG)
	hdrFG := lipgloss.Color(p.SidebarHeaderFG)
	selBG := lipgloss.Color(p.SidebarSelectBG)
	selFG := lipgloss.Color(p.SidebarSelectFG)
	muted := lipgloss.Color(p.MutedFG)

	lines := []string{
		lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Width(w).Render(" PULL REQUESTS"),
	}

	if pe.Loading {
		lines = append(lines, lipgloss.NewStyle().Background(bg).Foreground(muted).Width(w).Render(" Loading pull requests…"))
	} else if pe.ErrMsg != "" {
		lines = append(lines, lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(p.AccentRed)).Width(w).Render(" "+truncateStr(pe.ErrMsg, w-2)))
	}

	listH := h - len(lines)
	for i := 0; i < listH; i++ {
		idx := pe.ScrollY + i
		if idx >= len(pe.Rows) {
			lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
			continue
		}
		r := pe.Rows[idx]
		isSel := idx == pe.SelectedIdx && focused
		rBG, rFG := bg, fg
		if isSel {
			rBG, rFG = selBG, selFG
		}
		if r.IsCategory {
			chev := "▾ "
			if !r.Expanded {
				chev = "▸ "
			}
			txt := fmt.Sprintf(" %s%s (%d)", chev, r.Category, r.Count)
			lines = append(lines, lipgloss.NewStyle().Background(rBG).Foreground(rFG).Bold(true).Width(w).Render(truncateStr(txt, w)))
		} else {
			badge := "●"
			if r.PR.IsDraft {
				badge = "○"
			}
			txt := fmt.Sprintf("   %s #%d %s", badge, r.PR.Number, r.PR.Title)
			lines = append(lines, lipgloss.NewStyle().Background(rBG).Foreground(rFG).Width(w).Render(truncateStr(txt, w)))
		}
	}
	return strings.Join(lines[:h], "\n")
}

// SearchPanel implements VS Code's Cross-Diff Search sidebar (Ctrl+Shift+F).
type SearchPanel struct {
	Input       textinput.Model
	Matches     []model.SearchMatch
	SelectedIdx int
	ScrollY     int
}

func NewSearchPanel() *SearchPanel {
	ti := textinput.New()
	ti.Placeholder = "Search across changed files…"
	ti.CharLimit = 120
	return &SearchPanel{Input: ti}
}

func (sp *SearchPanel) RunSearch(files []model.FileEntry, patches map[string]string) {
	q := strings.ToLower(strings.TrimSpace(sp.Input.Value()))
	sp.Matches = nil
	sp.SelectedIdx = 0
	sp.ScrollY = 0
	if q == "" {
		return
	}
	for _, f := range files {
		raw := patches[f.Path]
		if raw == "" {
			raw = f.Patch
		}
		if raw == "" {
			continue
		}
		lineNum := 0
		for _, ln := range strings.Split(raw, "\n") {
			if strings.HasPrefix(ln, "@@ ") {
				// Quick line number extraction for jump-to-line
				if idx := strings.Index(ln, "+"); idx >= 0 {
					var n int
					_, _ = fmt.Sscanf(ln[idx+1:], "%d", &n)
					lineNum = n - 1
				}
				continue
			}
			if len(ln) == 0 || strings.HasPrefix(ln, "+++") || strings.HasPrefix(ln, "---") || strings.HasPrefix(ln, "diff --git") {
				continue
			}
			side := model.SideRight
			if ln[0] == '-' {
				side = model.SideLeft
			} else {
				lineNum++
			}
			body := ln[1:]
			if strings.Contains(strings.ToLower(body), q) {
				sp.Matches = append(sp.Matches, model.SearchMatch{
					Path:    f.Path,
					LineNum: lineNum,
					Side:    side,
					Text:    strings.TrimSpace(body),
				})
				if len(sp.Matches) >= 300 {
					return
				}
			}
		}
	}
}

func (sp *SearchPanel) Render(p theme.Palette, w, h int, focused bool) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.SidebarBG)
	fg := lipgloss.Color(p.SidebarFG)
	hdrFG := lipgloss.Color(p.SidebarHeaderFG)
	selBG := lipgloss.Color(p.SidebarSelectBG)
	selFG := lipgloss.Color(p.SidebarSelectFG)
	muted := lipgloss.Color(p.MutedFG)

	sp.Input.Width = w - 4
	lines := []string{
		lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Width(w).Render(" SEARCH DIFF"),
		lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Foreground(fg).Width(w).Render(" " + sp.Input.View()),
		lipgloss.NewStyle().Background(bg).Foreground(muted).Width(w).Render(fmt.Sprintf(" %d results", len(sp.Matches))),
	}

	listH := h - len(lines)
	for i := 0; i < listH; i++ {
		idx := sp.ScrollY + i
		if idx >= len(sp.Matches) {
			lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
			continue
		}
		m := sp.Matches[idx]
		isSel := idx == sp.SelectedIdx && focused
		rBG, rFG := bg, fg
		if isSel {
			rBG, rFG = selBG, selFG
		}
		txt := fmt.Sprintf(" %s:%d %s", m.Path, m.LineNum, m.Text)
		lines = append(lines, lipgloss.NewStyle().Background(rBG).Foreground(rFG).Width(w).Render(truncateStr(txt, w)))
	}
	return strings.Join(lines[:h], "\n")
}

// RenderChecksPanel renders the CI Checks sidebar view.
func RenderChecksPanel(p theme.Palette, checks []model.CheckRun, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.SidebarBG)
	fg := lipgloss.Color(p.SidebarFG)
	hdrFG := lipgloss.Color(p.SidebarHeaderFG)
	muted := lipgloss.Color(p.MutedFG)

	lines := []string{
		lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Width(w).Render(fmt.Sprintf(" CHECKS (%d)", len(checks))),
	}
	if len(checks) == 0 {
		lines = append(lines, lipgloss.NewStyle().Background(bg).Foreground(muted).Width(w).Render(" No CI checks available"))
	}
	for _, ck := range checks {
		if len(lines) >= h {
			break
		}
		icon := "●"
		col := muted
		switch ck.Status {
		case model.CheckSuccess:
			icon = "✓"
			col = lipgloss.Color(p.AccentGreen)
		case model.CheckFailure:
			icon = "✗"
			col = lipgloss.Color(p.AccentRed)
		case model.CheckPending:
			icon = "◔"
			col = lipgloss.Color(p.AccentAmber)
		}
		ic := lipgloss.NewStyle().Background(bg).Foreground(col).Bold(true).Render(" " + icon + " ")
		nm := lipgloss.NewStyle().Background(bg).Foreground(fg).Width(w - 3).Render(truncateStr(ck.Name, w-4))
		lines = append(lines, ic+nm)
	}
	for len(lines) < h {
		lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
	}
	return strings.Join(lines[:h], "\n")
}

// RenderSettingsPanel renders the quick VS Code Settings sidebar view.
func RenderSettingsPanel(p theme.Palette, splitMode, ignoreWS, nerdIcons bool, selIdx, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.SidebarBG)
	fg := lipgloss.Color(p.SidebarFG)
	hdrFG := lipgloss.Color(p.SidebarHeaderFG)
	selBG := lipgloss.Color(p.SidebarSelectBG)
	selFG := lipgloss.Color(p.SidebarSelectFG)

	diffLbl := "Side-by-Side (Split)"
	if !splitMode {
		diffLbl = "Inline (Unified)"
	}
	wsLbl := "Off"
	if ignoreWS {
		wsLbl = "On"
	}
	iconLbl := "Unicode"
	if nerdIcons {
		iconLbl = "Nerd Fonts"
	}

	opts := []string{
		"Theme: " + p.Name,
		"Diff Mode: " + diffLbl,
		"Ignore Whitespace: " + wsLbl,
		"Icons: " + iconLbl,
	}

	lines := []string{
		lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Width(w).Render(" SETTINGS (Enter/Click)"),
	}
	for i, opt := range opts {
		rBG, rFG := bg, fg
		if i == selIdx {
			rBG, rFG = selBG, selFG
		}
		lines = append(lines, lipgloss.NewStyle().Background(rBG).Foreground(rFG).Width(w).Render(" "+truncateStr(opt, w-2)))
	}
	for len(lines) < h {
		lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
	}
	return strings.Join(lines[:h], "\n")
}
