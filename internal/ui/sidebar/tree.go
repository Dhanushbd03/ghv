package sidebar

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
)

// NodeKind distinguishes rows in the VS Code Changes sidebar tree.
type NodeKind int

const (
	NodeDescription NodeKind = iota // "Description" pseudo-file at top of PR tree
	NodeSection                     // Collapsible "STAGED CHANGES (N)" / "CHANGES (N)" header
	NodeDir                         // Compact folder node (e.g. "internal/ui/diff")
	NodeFile                        // Changed file node
	NodeCommitsHdr                  // Collapsible "Commits (N)" header
	NodeCommit                      // Individual commit filter item
	NodeAllChanges                  // "All Changes" reset item inside Commits
)

// TreeRow is a flattened visible row in the sidebar file tree.
type TreeRow struct {
	Kind      NodeKind
	Depth     int
	Label     string
	FullPath  string // For NodeDir, NodeFile, or NodeSection (section name)
	EntryKey  string // Unique FileEntry.Key() (differentiates staged vs unstaged)
	File      *model.FileEntry
	Commit    *model.CommitInfo
	Expanded  bool
	IsActive  bool
}

// FileTree manages the VS Code Changes sidebar (staged/unstaged sections, compact folder tree, viewed progress, commits).
type FileTree struct {
	Files             []model.FileEntry
	Commits           []model.CommitInfo
	ActiveCommit      string
	IsGitHub          bool
	FlatMode          bool
	HideViewed        bool
	NerdIcons         bool
	Filter            string
	CollapsedDirs     map[string]bool
	CollapsedSections map[string]bool
	CommitsOpen       bool
	SelectedIdx       int
	ScrollY           int
	ActivePath        string // Currently open FileEntry.Key() or "__DESCRIPTION__"
	Rows              []TreeRow
}

// NewFileTree creates a new Changes sidebar tree.
func NewFileTree(isGitHub, nerdIcons bool) *FileTree {
	return &FileTree{
		IsGitHub:          isGitHub,
		NerdIcons:         nerdIcons,
		CollapsedDirs:     make(map[string]bool),
		CollapsedSections: make(map[string]bool),
	}
}

// SetData updates files and commits and rebuilds the flattened visible rows.
func (ft *FileTree) SetData(files []model.FileEntry, commits []model.CommitInfo, activeCommit string) {
	ft.Files = files
	ft.Commits = commits
	ft.ActiveCommit = activeCommit
	ft.Rebuild()
}

// Rebuild constructs the compact-folder tree (and Staged Changes / Changes sections for local git diffs).
func (ft *FileTree) Rebuild() {
	var rows []TreeRow

	if ft.IsGitHub {
		rows = append(rows, TreeRow{
			Kind:     NodeDescription,
			Depth:    0,
			Label:    "Description",
			FullPath: "__DESCRIPTION__",
			EntryKey: "__DESCRIPTION__",
			IsActive: ft.ActivePath == "__DESCRIPTION__",
		})
	}

	filterLower := strings.ToLower(strings.TrimSpace(ft.Filter))
	var filtered []model.FileEntry
	hasSections := false
	for _, f := range ft.Files {
		if ft.HideViewed && f.Viewed {
			continue
		}
		if filterLower != "" && !strings.Contains(strings.ToLower(f.Path), filterLower) {
			continue
		}
		if f.Section != "" {
			hasSections = true
		}
		filtered = append(filtered, f)
	}

	if hasSections {
		// Group into VS Code Source Control sections: Staged Changes, then Changes (Unstaged/Untracked).
		sectionOrder := []string{}
		bySection := make(map[string][]model.FileEntry)
		for _, f := range filtered {
			sec := f.Section
			if sec == "" {
				sec = "Changes"
			}
			if _, ok := bySection[sec]; !ok {
				sectionOrder = append(sectionOrder, sec)
			}
			bySection[sec] = append(bySection[sec], f)
		}
		// Ensure "Merge Changes" appears first, then "Staged Changes", then "Changes".
		sectionRank := func(s string) int {
			switch s {
			case "Merge Changes":
				return 0
			case "Staged Changes":
				return 1
			case "Changes":
				return 2
			default:
				return 3
			}
		}
		sort.SliceStable(sectionOrder, func(i, j int) bool {
			ri, rj := sectionRank(sectionOrder[i]), sectionRank(sectionOrder[j])
			if ri != rj {
				return ri < rj
			}
			return sectionOrder[i] < sectionOrder[j]
		})

		for _, sec := range sectionOrder {
			items := bySection[sec]
			expanded := !ft.CollapsedSections[sec]
			rows = append(rows, TreeRow{
				Kind:     NodeSection,
				Depth:    0,
				Label:    fmt.Sprintf("%s (%d)", sec, len(items)),
				FullPath: sec,
				Expanded: expanded,
			})
			if expanded {
				ft.appendFiles(items, sec, 1, &rows)
			}
		}
	} else {
		ft.appendFiles(filtered, "", 0, &rows)
	}

	if len(ft.Commits) > 0 {
		rows = append(rows, TreeRow{
			Kind:     NodeCommitsHdr,
			Depth:    0,
			Label:    fmt.Sprintf("Commits (%d)", len(ft.Commits)),
			Expanded: ft.CommitsOpen,
		})
		if ft.CommitsOpen {
			rows = append(rows, TreeRow{
				Kind:     NodeAllChanges,
				Depth:    1,
				Label:    "All Changes",
				IsActive: ft.ActiveCommit == "",
			})
			for i := range ft.Commits {
				c := ft.Commits[i]
				rows = append(rows, TreeRow{
					Kind:     NodeCommit,
					Depth:    1,
					Label:    fmt.Sprintf("%s %s", c.ShortSHA, c.Message),
					Commit:   &c,
					IsActive: ft.ActiveCommit == c.SHA,
				})
			}
		}
	}

	ft.Rows = rows
	if ft.SelectedIdx >= len(ft.Rows) {
		ft.SelectedIdx = len(ft.Rows) - 1
	}
	if ft.SelectedIdx < 0 {
		ft.SelectedIdx = 0
	}
}

func (ft *FileTree) appendFiles(items []model.FileEntry, secPrefix string, baseDepth int, rows *[]TreeRow) {
	if ft.FlatMode {
		sort.Slice(items, func(i, j int) bool { return items[i].Path < items[j].Path })
		for i := range items {
			f := items[i]
			*rows = append(*rows, TreeRow{
				Kind:     NodeFile,
				Depth:    baseDepth,
				Label:    f.Path,
				FullPath: f.Path,
				EntryKey: f.Key(),
				File:     &f,
				IsActive: ft.ActivePath == f.Key() || ft.ActivePath == f.Path,
			})
		}
		return
	}
	root := buildDirTree(items)
	compactDirTree(root)
	ft.flattenDir(root, secPrefix, baseDepth, rows)
}

type dirNode struct {
	name     string
	fullPath string
	dirs     map[string]*dirNode
	files    []model.FileEntry
}

func buildDirTree(files []model.FileEntry) *dirNode {
	root := &dirNode{dirs: make(map[string]*dirNode)}
	for _, f := range files {
		clean := path.Clean(strings.ReplaceAll(f.Path, "\\", "/"))
		dir := path.Dir(clean)
		if dir == "." || dir == "/" {
			root.files = append(root.files, f)
			continue
		}
		parts := strings.Split(dir, "/")
		cur := root
		accum := ""
		for _, part := range parts {
			if accum == "" {
				accum = part
			} else {
				accum += "/" + part
			}
			next, ok := cur.dirs[part]
			if !ok {
				next = &dirNode{name: part, fullPath: accum, dirs: make(map[string]*dirNode)}
				cur.dirs[part] = next
			}
			cur = next
		}
		cur.files = append(cur.files, f)
	}
	return root
}

// compactDirTree collapses single-child directory chains (e.g. internal/ui/sidebar) like VS Code.
func compactDirTree(n *dirNode) {
	for _, child := range n.dirs {
		compactDirTree(child)
	}
	if n.name != "" && len(n.files) == 0 && len(n.dirs) == 1 {
		for _, only := range n.dirs {
			n.name = n.name + "/" + only.name
			n.fullPath = only.fullPath
			n.dirs = only.dirs
			n.files = only.files
		}
	}
}

func (ft *FileTree) flattenDir(n *dirNode, secPrefix string, depth int, out *[]TreeRow) {
	dirNames := make([]string, 0, len(n.dirs))
	for k := range n.dirs {
		dirNames = append(dirNames, k)
	}
	sort.Strings(dirNames)
	for _, k := range dirNames {
		d := n.dirs[k]
		dirKey := d.fullPath
		if secPrefix != "" {
			dirKey = secPrefix + "\x00" + d.fullPath
		}
		expanded := !ft.CollapsedDirs[dirKey]
		*out = append(*out, TreeRow{
			Kind:     NodeDir,
			Depth:    depth,
			Label:    d.name,
			FullPath: dirKey,
			Expanded: expanded,
		})
		if expanded {
			ft.flattenDir(d, secPrefix, depth+1, out)
		}
	}

	sort.Slice(n.files, func(i, j int) bool {
		return path.Base(n.files[i].Path) < path.Base(n.files[j].Path)
	})
	for i := range n.files {
		f := n.files[i]
		*out = append(*out, TreeRow{
			Kind:     NodeFile,
			Depth:    depth,
			Label:    path.Base(f.Path),
			FullPath: f.Path,
			EntryKey: f.Key(),
			File:     &f,
			IsActive: ft.ActivePath == f.Key() || ft.ActivePath == f.Path,
		})
	}
}

// ViewedCounts returns (viewedCount, totalCount).
func (ft *FileTree) ViewedCounts() (int, int) {
	v := 0
	for _, f := range ft.Files {
		if f.Viewed {
			v++
		}
	}
	return v, len(ft.Files)
}

// Move moves selection up/down by delta and keeps it within viewport height.
func (ft *FileTree) Move(delta, viewHeight int) {
	if len(ft.Rows) == 0 {
		return
	}
	ft.SelectedIdx += delta
	if ft.SelectedIdx < 0 {
		ft.SelectedIdx = 0
	}
	if ft.SelectedIdx >= len(ft.Rows) {
		ft.SelectedIdx = len(ft.Rows) - 1
	}
	ft.EnsureVisible(viewHeight)
}

// EnsureVisible adjusts ScrollY so SelectedIdx is visible.
func (ft *FileTree) EnsureVisible(viewHeight int) {
	if viewHeight <= 0 {
		return
	}
	if ft.SelectedIdx < ft.ScrollY {
		ft.ScrollY = ft.SelectedIdx
	}
	if ft.SelectedIdx >= ft.ScrollY+viewHeight {
		ft.ScrollY = ft.SelectedIdx - viewHeight + 1
	}
	if ft.ScrollY < 0 {
		ft.ScrollY = 0
	}
}

// SelectedRow returns the currently highlighted TreeRow, if any.
func (ft *FileTree) SelectedRow() (TreeRow, bool) {
	if ft.SelectedIdx < 0 || ft.SelectedIdx >= len(ft.Rows) {
		return TreeRow{}, false
	}
	return ft.Rows[ft.SelectedIdx], true
}

// CollapseAll collapses all directories in the tree.
func (ft *FileTree) CollapseAll() {
	for _, r := range ft.Rows {
		if r.Kind == NodeDir {
			ft.CollapsedDirs[r.FullPath] = true
		}
	}
	ft.Rebuild()
}

// Render renders the Changes sidebar panel inside width w and height h.
func (ft *FileTree) Render(p theme.Palette, title string, w, h int, focused bool) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	bg := lipgloss.Color(p.SidebarBG)
	fg := lipgloss.Color(p.SidebarFG)
	hdrFG := lipgloss.Color(p.SidebarHeaderFG)
	selBG := lipgloss.Color(p.SidebarSelectBG)
	selFG := lipgloss.Color(p.SidebarSelectFG)
	muted := lipgloss.Color(p.MutedFG)

	var lines []string

	// Row 0: VS Code Sidebar Section Header + inline toolbar buttons [⊞] [⊟]
	hdrTitle := strings.ToUpper(truncateStr(title, w-8))
	modeIcon := "⊞"
	if ft.FlatMode {
		modeIcon = "☰"
	}
	hdrRight := modeIcon + " ⊟"
	pad := w - len([]rune(hdrTitle)) - len([]rune(hdrRight)) - 2
	if pad < 1 {
		pad = 1
	}
	hdrLine := lipgloss.NewStyle().Background(bg).Foreground(hdrFG).Bold(true).Width(w).
		Render(" " + hdrTitle + strings.Repeat(" ", pad) + hdrRight + " ")
	lines = append(lines, hdrLine)

	// Row 1: Reviewed progress bar (in GitHub PR mode) or staged/unstaged summary
	viewed, total := ft.ViewedCounts()
	if ft.IsGitHub && total > 0 {
		barW := w - 16
		if barW < 4 {
			barW = 4
		}
		filled := (viewed * barW) / total
		if filled > barW {
			filled = barW
		}
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(p.AccentGreen)).Background(bg).Render(strings.Repeat("▓", filled)) +
			lipgloss.NewStyle().Foreground(muted).Background(bg).Render(strings.Repeat("░", barW-filled))
		lbl := lipgloss.NewStyle().Foreground(muted).Background(bg).Render(fmt.Sprintf(" %d/%d viewed", viewed, total))
		lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(" "+bar+lbl))
	} else {
		mergeN, stagedN, unstagedN := 0, 0, 0
		for _, f := range ft.Files {
			switch f.Section {
			case "Merge Changes":
				mergeN++
			case "Staged Changes":
				stagedN++
			case "Changes":
				unstagedN++
			}
		}
		summary := fmt.Sprintf(" %d changed files", total)
		if mergeN > 0 {
			summary = fmt.Sprintf(" ⚡%d merge • %d staged • %d unstaged", mergeN, stagedN, unstagedN)
		} else if stagedN > 0 || unstagedN > 0 {
			summary = fmt.Sprintf(" %d staged • %d unstaged", stagedN, unstagedN)
		}
		lines = append(lines, lipgloss.NewStyle().Background(bg).Foreground(muted).Width(w).Render(truncateStr(summary, w)))
	}

	listH := h - len(lines)
	if listH < 0 {
		listH = 0
	}

	for i := 0; i < listH; i++ {
		rowIdx := ft.ScrollY + i
		if rowIdx >= len(ft.Rows) {
			lines = append(lines, lipgloss.NewStyle().Background(bg).Width(w).Render(""))
			continue
		}
		row := ft.Rows[rowIdx]
		isSel := rowIdx == ft.SelectedIdx && focused
		rowBG := bg
		rowFG := fg
		if isSel {
			rowBG = selBG
			rowFG = selFG
		} else if row.IsActive {
			rowBG = lipgloss.Color(p.SidebarHoverBG)
		}

		indent := strings.Repeat("  ", row.Depth)
		var text string
		switch row.Kind {
		case NodeDescription:
			text = "  ▤ Description"
		case NodeSection:
			chev := "▾ "
			if !row.Expanded {
				chev = "▸ "
			}
			secColor := lipgloss.Color(p.AccentAmber)
			switch row.FullPath {
			case "Merge Changes":
				secColor = lipgloss.Color(p.AccentRed)
			case "Staged Changes":
				secColor = lipgloss.Color(p.AccentGreen)
			}
			if isSel {
				secColor = selFG
			}
			secText := " " + chev + strings.ToUpper(row.Label)
			lines = append(lines, lipgloss.NewStyle().Background(rowBG).Foreground(secColor).Bold(true).Width(w).Render(truncateStr(secText, w)))
			continue
		case NodeDir:
			chev := "▾ "
			if !row.Expanded {
				chev = "▸ "
			}
			text = " " + indent + chev + row.Label
		case NodeFile:
			f := row.File
			chk := ""
			if ft.IsGitHub {
				if f.Viewed {
					chk = "[✓] "
				} else {
					chk = "[ ] "
				}
			}
			icon := theme.FileIcon(f.Path, ft.NerdIcons)
			stLetter := string(f.Status)
			stats := fmt.Sprintf("+%d-%d", f.Additions, f.Deletions)
			if f.ConflictCount > 0 {
				stats = fmt.Sprintf("⚡%d", f.ConflictCount)
			}
			cmt := ""
			if f.CommentCount > 0 {
				cmt = fmt.Sprintf(" 💬%d", f.CommentCount)
			}
			left := fmt.Sprintf(" %s%s%s %s", indent, chk, icon, row.Label)
			right := fmt.Sprintf("%s %s%s ", stLetter, stats, cmt)
			avail := w - len([]rune(right))
			if avail < 6 {
				avail = 6
			}
			left = truncateStr(left, avail)
			gap := w - len([]rune(left)) - len([]rune(right))
			if gap < 1 {
				gap = 1
			}

			stColor := lipgloss.Color(p.AccentAmber)
			switch f.Status {
			case model.StatusAdded, model.StatusUntracked:
				stColor = lipgloss.Color(p.AccentGreen)
			case model.StatusDeleted, model.StatusConflicted:
				stColor = lipgloss.Color(p.AccentRed)
			case model.StatusRenamed:
				stColor = lipgloss.Color(p.AccentBlue)
			}
			if isSel {
				stColor = selFG
			}

			leftRendered := lipgloss.NewStyle().Background(rowBG).Foreground(rowFG).Render(left + strings.Repeat(" ", gap))
			stRendered := lipgloss.NewStyle().Background(rowBG).Foreground(stColor).Bold(true).Render(stLetter)
			statRendered := lipgloss.NewStyle().Background(rowBG).Foreground(muted).Render(" " + stats + cmt + " ")
			if isSel {
				statRendered = lipgloss.NewStyle().Background(rowBG).Foreground(selFG).Render(" " + stats + cmt + " ")
			}
			lines = append(lines, leftRendered+stRendered+statRendered)
			continue
		case NodeCommitsHdr:
			chev := "▾ "
			if !row.Expanded {
				chev = "▸ "
			}
			text = " " + chev + row.Label
		case NodeAllChanges:
			mark := "  "
			if row.IsActive {
				mark = "● "
			}
			text = "   " + mark + row.Label
		case NodeCommit:
			mark := "  "
			if row.IsActive {
				mark = "● "
			}
			text = "   " + mark + row.Label
		}

		lines = append(lines, lipgloss.NewStyle().Background(rowBG).Foreground(rowFG).Width(w).Render(truncateStr(text, w)))
	}

	return strings.Join(lines[:h], "\n")
}

func truncateStr(s string, maxCols int) string {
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
