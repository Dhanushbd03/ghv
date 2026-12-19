package overlays

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
)

// CommandItem is a single action in the VS Code Command Palette (>).
type CommandItem struct {
	ID       string
	Label    string
	Shortcut string
}

// QuickInputItem is a filtered row in the Unified VS Code Quick Input (Ctrl+P / >).
type QuickInputItem struct {
	IsCommand bool
	ID        string // File path or Command ID
	Label     string
	Detail    string
}

// QuickInput implements VS Code's unified Ctrl+P (Quick Open) & > / F1 (Command Palette).
type QuickInput struct {
	Open        bool
	Input       textinput.Model
	Files       []model.FileEntry
	Commands    []CommandItem
	Filtered    []QuickInputItem
	SelectedIdx int
}

func NewQuickInput(cmds []CommandItem) *QuickInput {
	ti := textinput.New()
	ti.Placeholder = "Search files by name (type '>' for Command Palette)"
	ti.CharLimit = 120
	return &QuickInput{
		Input:    ti,
		Commands: cmds,
	}
}

func (q *QuickInput) Show(files []model.FileEntry, commandMode bool) {
	q.Open = true
	q.Files = files
	q.SelectedIdx = 0
	if commandMode {
		q.Input.SetValue(">")
		q.Input.CursorEnd()
	} else {
		q.Input.SetValue("")
	}
	q.Input.Focus()
	q.Filter()
}

func (q *QuickInput) Close() {
	q.Open = false
	q.Input.Blur()
}

func (q *QuickInput) Filter() {
	raw := q.Input.Value()
	q.Filtered = nil
	if strings.HasPrefix(raw, ">") {
		query := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, ">")))
		for _, c := range q.Commands {
			if query == "" || fuzzyMatch(strings.ToLower(c.Label), query) {
				q.Filtered = append(q.Filtered, QuickInputItem{
					IsCommand: true,
					ID:        c.ID,
					Label:     c.Label,
					Detail:    c.Shortcut,
				})
			}
		}
	} else {
		query := strings.ToLower(strings.TrimSpace(raw))
		for _, f := range q.Files {
			if query == "" || fuzzyMatch(strings.ToLower(f.Path), query) {
				detail := fmt.Sprintf("%s +%d -%d", f.Status, f.Additions, f.Deletions)
				if f.Section == "Staged Changes" {
					detail = "[Staged] " + detail
				} else if f.Section == "Changes" {
					detail = "[Unstaged] " + detail
				}
				q.Filtered = append(q.Filtered, QuickInputItem{
					IsCommand: false,
					ID:        f.Key(),
					Label:     f.Path,
					Detail:    detail,
				})
			}
		}
	}
	if q.SelectedIdx >= len(q.Filtered) {
		q.SelectedIdx = 0
	}
}

func (q *QuickInput) Move(delta int) {
	if len(q.Filtered) == 0 {
		return
	}
	q.SelectedIdx = (q.SelectedIdx + delta + len(q.Filtered)) % len(q.Filtered)
}

func (q *QuickInput) Selected() (QuickInputItem, bool) {
	if q.SelectedIdx < 0 || q.SelectedIdx >= len(q.Filtered) {
		return QuickInputItem{}, false
	}
	return q.Filtered[q.SelectedIdx], true
}

func (q *QuickInput) Render(p theme.Palette, maxW int) string {
	boxW := minInt(72, maxW-6)
	if boxW < 30 {
		boxW = 30
	}
	q.Input.Width = boxW - 6

	bg := lipgloss.Color(p.OverlayBG)
	selBG := lipgloss.Color(p.OverlayItemBG)
	fg := lipgloss.Color(p.EditorFG)
	muted := lipgloss.Color(p.MutedFG)

	var rows []string
	rows = append(rows, lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Foreground(fg).Width(boxW-2).Render(" "+q.Input.View()))

	maxItems := 10
	start := 0
	if q.SelectedIdx >= maxItems {
		start = q.SelectedIdx - maxItems + 1
	}
	for i := start; i < len(q.Filtered) && i < start+maxItems; i++ {
		it := q.Filtered[i]
		rBG := bg
		if i == q.SelectedIdx {
			rBG = selBG
		}
		avail := boxW - 4 - len([]rune(it.Detail)) - 2
		if avail < 10 {
			avail = 10
		}
		lbl := truncateRunes(it.Label, avail)
		gap := maxInt(1, boxW-2-len([]rune(lbl))-len([]rune(it.Detail))-2)
		line := lipgloss.NewStyle().Background(rBG).Foreground(fg).Render(" "+lbl+strings.Repeat(" ", gap)) +
			lipgloss.NewStyle().Background(rBG).Foreground(muted).Render(it.Detail+" ")
		rows = append(rows, line)
	}
	if len(q.Filtered) == 0 {
		rows = append(rows, lipgloss.NewStyle().Background(bg).Foreground(muted).Width(boxW-2).Render(" No matching items"))
	}

	return lipgloss.NewStyle().
		Background(bg).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.AccentBlue)).
		Render(strings.Join(rows, "\n"))
}

// ReviewModal is the VS Code "Finish Your Review" modal (Ctrl+R).
type ReviewModal struct {
	Open         bool
	PendingCount int
	EventIdx     int // 0: Comment, 1: Approve, 2: Request Changes
	Body         textarea.Model
}

var reviewEvents = []struct {
	Event model.ReviewEvent
	Label string
}{
	{model.ReviewCommentEvent, "Comment"},
	{model.ReviewApprove, "Approve"},
	{model.ReviewRequestChgs, "Request Changes"},
}

func NewReviewModal() *ReviewModal {
	ta := textarea.New()
	ta.Placeholder = "Leave a review summary comment…"
	ta.SetHeight(4)
	ta.CharLimit = 4000
	return &ReviewModal{Body: ta}
}

func (rm *ReviewModal) Show(pendingCount int) {
	rm.Open = true
	rm.PendingCount = pendingCount
	rm.EventIdx = 0
	rm.Body.Reset()
	rm.Body.Focus()
}

func (rm *ReviewModal) Close() {
	rm.Open = false
	rm.Body.Blur()
}

func (rm *ReviewModal) SelectedEvent() model.ReviewEvent {
	return reviewEvents[rm.EventIdx].Event
}

func (rm *ReviewModal) NextEvent() {
	rm.EventIdx = (rm.EventIdx + 1) % len(reviewEvents)
}

func (rm *ReviewModal) Render(p theme.Palette, maxW int) string {
	boxW := minInt(66, maxW-6)
	if boxW < 34 {
		boxW = 34
	}
	rm.Body.SetWidth(boxW - 6)

	bg := lipgloss.Color(p.OverlayBG)
	fg := lipgloss.Color(p.EditorFG)
	title := "Finish Your Review"
	if rm.PendingCount > 0 {
		title = fmt.Sprintf("Finish Your Review (%d pending comments)", rm.PendingCount)
	}

	var radios []string
	for i, ev := range reviewEvents {
		mark := "( )"
		st := lipgloss.NewStyle().Background(bg).Foreground(fg)
		if i == rm.EventIdx {
			mark = "(●)"
			st = st.Foreground(lipgloss.Color(p.AccentBlue)).Bold(true)
		}
		radios = append(radios, st.Render(mark+" "+ev.Label))
	}

	body := strings.Join([]string{
		lipgloss.NewStyle().Background(bg).Foreground(fg).Bold(true).Render(title),
		"",
		strings.Join(radios, "   ") + "   (Tab to switch)",
		"",
		rm.Body.View(),
		"",
		lipgloss.NewStyle().Background(bg).Foreground(lipgloss.Color(p.AccentGreen)).Render("[Ctrl+S: Submit Review]   [Esc: Cancel]"),
	}, "\n")

	return lipgloss.NewStyle().
		Background(bg).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.AccentBlue)).
		Render(body)
}

// RenderHelpModal renders the VS Code keybinding & mouse gesture cheat sheet (?).
func RenderHelpModal(p theme.Palette, maxW int) string {
	lines := []string{
		"ghv — VS Code Keybindings & Mouse Gestures",
		"",
		"Workbench & Navigation",
		"  Ctrl+P              Quick Open changed file (type '>' for Command Palette)",
		"  F1 / Ctrl+Shift+P   Open Command Palette",
		"  Ctrl+B              Toggle Primary Side Bar (drag border to resize)",
		"  Ctrl+Shift+F        Search across all changed files in diff",
		"  Ctrl+W / Ctrl+Tab   Close active tab / Switch open editor tabs",
		"  Ctrl+1 / Ctrl+2     Focus Sidebar / Focus Diff Editor",
		"",
		"Diff Editor",
		"  F7 / Shift+F7       Next / Previous change hunk (also Alt+Down / Alt+Up)",
		"  Alt+V               Toggle Side-by-Side (Split) ↔ Inline (Unified)",
		"  Ctrl+F              Floating Find widget (Enter/Shift+Enter next/prev)",
		"  Left / Right        Horizontal scroll long lines",
		"  Click Overview Ruler  Jump directly to any change or comment",
		"",
		"Local Git Source Control",
		"  s / u / Space       Stage / Unstage / Toggle selected file",
		"  S / U               Stage All / Unstage All changes",
		"  e / Ctrl+E          Edit current file inside ghv (Ctrl+S Save, Ctrl+Z Undo, Esc Diff)",
		"",
		"GitHub Pull Request Reviews",
		"  Enter / Click [+]   Add inline comment on hovered/selected line",
		"  Drag line gutter    Add multi-line range comment",
		"  r / c / v           Reply to thread / Collapse thread / Resolve thread",
		"  Space / Alt+M       Toggle File Viewed [✓] (synced with GitHub)",
		"  Ctrl+R              Finish & Submit Review (Approve / Request Changes)",
		"",
		"Press Esc or ? to close",
	}
	return lipgloss.NewStyle().
		Background(lipgloss.Color(p.OverlayBG)).
		Foreground(lipgloss.Color(p.EditorFG)).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(p.AccentBlue)).
		MaxWidth(minInt(78, maxW-4)).
		Render(strings.Join(lines, "\n"))
}

func fuzzyMatch(haystack, needle string) bool {
	if strings.Contains(haystack, needle) {
		return true
	}
	ni := 0
	for i := 0; i < len(haystack) && ni < len(needle); i++ {
		if haystack[i] == needle[ni] {
			ni++
		}
	}
	return ni == len(needle)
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
