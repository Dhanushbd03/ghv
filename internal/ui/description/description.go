package description

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
)

// Model renders the VS Code GitHub Pull Request "Description" editor tab.
type Model struct {
	Meta         model.PRMetadata
	Checks       []model.CheckRun
	PendingCount int
	ScrollY      int
	cachedBody   string
	cachedWidth  int
	cachedStyle  string
}

func (m *Model) SetData(meta model.PRMetadata, checks []model.CheckRun, pendingCount int) {
	m.Meta = meta
	m.Checks = checks
	m.PendingCount = pendingCount
	m.cachedWidth = 0
}

func (m *Model) Scroll(delta int) {
	m.ScrollY += delta
	if m.ScrollY < 0 {
		m.ScrollY = 0
	}
}

func (m *Model) Render(p theme.Palette, w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.EditorBG)
	fg := lipgloss.Color(p.EditorFG)
	muted := lipgloss.Color(p.MutedFG)

	var sections []string

	// Title + State Badge
	stateColor := p.AccentGreen
	stateLbl := m.Meta.State
	if m.Meta.IsDraft {
		stateColor = p.MutedFG
		stateLbl = "DRAFT"
	} else if m.Meta.State == "MERGED" {
		stateColor = p.AccentPurple
	} else if m.Meta.State == "CLOSED" {
		stateColor = p.AccentRed
	}
	badge := lipgloss.NewStyle().Background(lipgloss.Color(stateColor)).Foreground(lipgloss.Color("#ffffff")).Bold(true).Padding(0, 1).Render(stateLbl)
	title := lipgloss.NewStyle().Foreground(fg).Bold(true).Render(fmt.Sprintf(" %s #%d", m.Meta.Title, m.Meta.Number))
	sections = append(sections, badge+title)

	// Branch + Author + Diff Stats
	sub := fmt.Sprintf("@%s wants to merge %s → %s   (+%d -%d across %d files)",
		m.Meta.Author, m.Meta.HeadRef, m.Meta.BaseRef, m.Meta.Additions, m.Meta.Deletions, m.Meta.ChangedFiles)
	sections = append(sections, lipgloss.NewStyle().Foreground(muted).Render(sub))

	// Labels & Reviewers
	if len(m.Meta.Labels) > 0 {
		lbls := make([]string, len(m.Meta.Labels))
		for i, l := range m.Meta.Labels {
			lbls[i] = lipgloss.NewStyle().Background(lipgloss.Color(p.SidebarSelectBG)).Foreground(lipgloss.Color("#ffffff")).Padding(0, 1).Render(l)
		}
		sections = append(sections, "Labels: "+strings.Join(lbls, " "))
	}
	if len(m.Meta.Reviewers) > 0 {
		revs := make([]string, len(m.Meta.Reviewers))
		for i, r := range m.Meta.Reviewers {
			revs[i] = fmt.Sprintf("@%s (%s)", r.Login, r.State)
		}
		sections = append(sections, lipgloss.NewStyle().Foreground(muted).Render("Reviewers: "+strings.Join(revs, ", ")))
	}

	// Quick Action Bar
	revBtn := "[Ctrl+R: Finish / Submit Review]"
	if m.PendingCount > 0 {
		revBtn = fmt.Sprintf("[Ctrl+R: Finish Review (%d pending)]", m.PendingCount)
	}
	sections = append(sections, lipgloss.NewStyle().Foreground(lipgloss.Color(p.AccentBlue)).Bold(true).Render(revBtn))
	sections = append(sections, lipgloss.NewStyle().Foreground(lipgloss.Color(p.SidebarBorder)).Render(strings.Repeat("─", maxInt(10, w-4))))

	// Markdown PR Body rendered with glamour (cached per width/theme)
	bodyW := maxInt(20, w-6)
	if m.cachedWidth != bodyW || m.cachedStyle != p.GlamourStyle {
		raw := strings.TrimSpace(m.Meta.Body)
		if raw == "" {
			raw = "_No description provided._"
		}
		r, err := glamour.NewTermRenderer(
			glamour.WithStandardStyle(p.GlamourStyle),
			glamour.WithWordWrap(bodyW),
		)
		if err == nil {
			if out, err := r.Render(raw); err == nil {
				m.cachedBody = strings.TrimSpace(out)
			} else {
				m.cachedBody = raw
			}
		} else {
			m.cachedBody = raw
		}
		m.cachedWidth = bodyW
		m.cachedStyle = p.GlamourStyle
	}
	sections = append(sections, m.cachedBody)

	// CI Checks Summary
	if len(m.Checks) > 0 {
		sections = append(sections, "")
		sections = append(sections, lipgloss.NewStyle().Foreground(fg).Bold(true).Render(fmt.Sprintf("Checks (%d)", len(m.Checks))))
		for _, ck := range m.Checks {
			icon := "●"
			col := p.MutedFG
			switch ck.Status {
			case model.CheckSuccess:
				icon = "✓"
				col = p.AccentGreen
			case model.CheckFailure:
				icon = "✗"
				col = p.AccentRed
			case model.CheckPending:
				icon = "◔"
				col = p.AccentAmber
			}
			sections = append(sections, lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render("  "+icon+" ")+
				lipgloss.NewStyle().Foreground(fg).Render(ck.Name))
		}
	}

	full := strings.Join(sections, "\n")
	allLines := strings.Split(full, "\n")
	if m.ScrollY >= len(allLines) {
		m.ScrollY = maxInt(0, len(allLines)-1)
	}

	out := make([]string, 0, h)
	for i := 0; i < h; i++ {
		idx := m.ScrollY + i
		if idx < len(allLines) {
			out = append(out, lipgloss.NewStyle().Background(bg).Width(w).Padding(0, 2).Render(allLines[idx]))
		} else {
			out = append(out, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
		}
	}
	return strings.Join(out, "\n")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
