package activitybar

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/theme"
)

// View identifies which Primary Side Bar panel is active.
type View int

const (
	ViewChanges View = iota
	ViewPRs
	ViewSearch
	ViewChecks
	ViewSettings
)

type item struct {
	view  View
	icon  string
	label string
}

var items = []item{
	{ViewChanges, "☰", "Changes"},
	{ViewPRs, "⎇", "Pull Requests"},
	{ViewSearch, "⌕", "Search Diff"},
	{ViewChecks, "✓", "Checks"},
	{ViewSettings, "⚙", "Settings"},
}

// Width is the fixed column width of the VS Code Activity Bar.
const Width = 4

// Model renders the far-left VS Code Activity Bar.
type Model struct {
	Active       View
	SidebarOpen  bool
	PendingCount int
	ChecksFailed int
}

// HitTest maps a mouse Y coordinate (relative to top of Activity Bar) to a View.
func (m Model) HitTest(y int) (View, bool) {
	// Each icon occupies 2 rows (icon + spacer), starting at row 1.
	if y < 1 {
		return ViewChanges, false
	}
	idx := (y - 1) / 2
	if idx >= 0 && idx < len(items) {
		return items[idx].view, true
	}
	return ViewChanges, false
}

// Render renders the vertical Activity Bar of height h.
func (m Model) Render(p theme.Palette, h int) string {
	if h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.ActivityBarBG)
	fgMuted := lipgloss.Color(p.ActivityBarFG)
	fgActive := lipgloss.Color(p.ActivityBarActive)
	accent := lipgloss.Color(p.AccentBlue)

	emptyRow := lipgloss.NewStyle().Background(bg).Width(Width).Render("")
	lines := make([]string, 0, h)
	lines = append(lines, emptyRow)

	for _, it := range items {
		isActive := m.SidebarOpen && m.Active == it.view
		barChar := " "
		barColor := bg
		iconColor := fgMuted
		if isActive {
			barChar = "▎"
			barColor = accent
			iconColor = fgActive
		}
		if it.view == ViewChecks && m.ChecksFailed > 0 {
			iconColor = lipgloss.Color(p.AccentRed)
		}

		leftBar := lipgloss.NewStyle().Foreground(barColor).Background(bg).Render(barChar)
		iconStr := lipgloss.NewStyle().Foreground(iconColor).Background(bg).Bold(isActive).Render(" " + it.icon + " ")
		lines = append(lines, leftBar+iconStr)
		lines = append(lines, emptyRow)
	}

	for len(lines) < h {
		lines = append(lines, emptyRow)
	}
	return strings.Join(lines[:h], "\n")
}
