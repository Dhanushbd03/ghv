package workbench

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dhanush/github-viewer/internal/auth"
	"github.com/dhanush/github-viewer/internal/config"
	"github.com/dhanush/github-viewer/internal/diff"
	ghclient "github.com/dhanush/github-viewer/internal/github"
	"github.com/dhanush/github-viewer/internal/model"
	"github.com/dhanush/github-viewer/internal/theme"
	"github.com/dhanush/github-viewer/internal/ui/activitybar"
	"github.com/dhanush/github-viewer/internal/ui/codeeditor"
	"github.com/dhanush/github-viewer/internal/ui/description"
	"github.com/dhanush/github-viewer/internal/ui/diffeditor"
	"github.com/dhanush/github-viewer/internal/ui/overlays"
	"github.com/dhanush/github-viewer/internal/ui/sidebar"
)

type focusArea int

const (
	focusEditor focusArea = iota
	focusSidebar
)

type dragTarget int

const (
	dragNone dragTarget = iota
	dragSidebarSash
	dragSplitDivider
	dragRuler
	dragLineRange
)

// EditorTab represents an open tab in the VS Code Editor Tab Bar (Preview or Pinned).
type EditorTab struct {
	ID            string // File path or "__DESCRIPTION__"
	Title         string
	IsDescription bool
	IsPreview     bool // Italicized in VS Code; reused on single-click until pinned
}

// Options configures the initial state of the VS Code Workbench.
type Options struct {
	Config          config.Config
	Source          model.DiffSource
	GitHubClient    *ghclient.Client
	Repo            auth.RepoRef
	InitialView     activitybar.View
	InitialPRState  string
	OpenDescription bool
}

// Async Bubble Tea messages.
type (
	prCategoriesMsg struct {
		cats []model.PRCategory
		err  error
	}
	prLoadedMsg struct {
		prov *ghclient.PRProvider
		err  error
	}
	patchLoadedMsg struct {
		path  string
		patch string
		err   error
	}
	contextExpandedMsg struct {
		path    string
		hunkIdx int
		lines   []model.DiffLine
		err     error
	}
	statusToastMsg struct {
		text  string
		isErr bool
	}
	commitFilteredMsg struct {
		files []model.FileEntry
		err   error
	}
	gitReloadedMsg struct {
		toast string
		err   error
	}
	editorFinishedMsg struct {
		err error
	}
)

// Model is the root VS Code Workbench Bubble Tea model.
type Model struct {
	width  int
	height int

	cfg          config.Config
	palette      theme.Palette
	nerdIcons    bool
	source       model.DiffSource
	ghClient     *ghclient.Client
	repo         auth.RepoRef
	prState      string
	highlighter  *diff.Highlighter
	patchesCache map[string]string

	// Layout state
	activity     activitybar.Model
	sidebarOpen  bool
	sidebarWidth int
	focus        focusArea
	splitPinned  bool
	splitMode    bool
	ignoreWS     bool

	// Sub-models
	fileTree    *sidebar.FileTree
	prExplorer  *sidebar.PRExplorer
	searchPanel *sidebar.SearchPanel
	settingsIdx int
	diffEd      *diffeditor.Model
	codeEd      *codeeditor.Model
	descTab     *description.Model
	quickInput  *overlays.QuickInput
	reviewModal *overlays.ReviewModal
	helpOpen    bool

	// Multi-tab state
	tabs      []EditorTab
	activeTab int

	// Mouse / drag state
	dragging     dragTarget
	lastClickAt  time.Time
	lastClickRow int

	// Status toast
	toastText string
	toastErr  bool
}

// New creates the VS Code Workbench model.
func New(opts Options) *Model {
	p := theme.ByName(opts.Config.Theme)
	hl := diff.NewHighlighter(p.ChromaStyle, 4096)
	split := opts.Config.DiffMode != "unified"
	nerd := opts.Config.Icons == "nerd"
	isGH := opts.Source != nil && opts.Source.IsGitHub()

	cmds := []overlays.CommandItem{
		{ID: "toggle_split", Label: "Diff: Toggle Side-by-Side / Inline View", Shortcut: "Alt+V"},
		{ID: "toggle_sidebar", Label: "View: Toggle Primary Side Bar", Shortcut: "Ctrl+B"},
		{ID: "toggle_ws", Label: "Diff: Toggle Ignore Trim Whitespace", Shortcut: ""},
		{ID: "toggle_viewed", Label: "GitHub PR: Toggle Current File Viewed", Shortcut: "Alt+M"},
		{ID: "stage_file", Label: "Git: Stage Current File", Shortcut: "s"},
		{ID: "unstage_file", Label: "Git: Unstage Current File", Shortcut: "u"},
		{ID: "stage_all", Label: "Git: Stage All Changes", Shortcut: "S"},
		{ID: "unstage_all", Label: "Git: Unstage All Changes", Shortcut: "U"},
		{ID: "edit_file", Label: "File: Edit Current File (Built-in Editor)", Shortcut: "e / Ctrl+E"},
		{ID: "conflict_current", Label: "Merge Conflict: Accept Current Change", Shortcut: "Alt+1"},
		{ID: "conflict_incoming", Label: "Merge Conflict: Accept Incoming Change", Shortcut: "Alt+2"},
		{ID: "conflict_both", Label: "Merge Conflict: Accept Both Changes", Shortcut: "Alt+3"},
		{ID: "conflict_all_current", Label: "Merge Conflict: Accept All Current Changes", Shortcut: ""},
		{ID: "conflict_all_incoming", Label: "Merge Conflict: Accept All Incoming Changes", Shortcut: ""},
		{ID: "conflict_next", Label: "Merge Conflict: Go to Next Conflict", Shortcut: "F7"},
		{ID: "conflict_prev", Label: "Merge Conflict: Go to Previous Conflict", Shortcut: "Shift+F7"},
		{ID: "next_change", Label: "Diff: Go to Next Change", Shortcut: "F7"},
		{ID: "prev_change", Label: "Diff: Go to Previous Change", Shortcut: "Shift+F7"},
		{ID: "find", Label: "Find in Diff", Shortcut: "Ctrl+F"},
		{ID: "search_all", Label: "Search Across All Changed Files", Shortcut: "Ctrl+Shift+F"},
		{ID: "submit_review", Label: "GitHub PR: Finish / Submit Review", Shortcut: "Ctrl+R"},
		{ID: "open_desc", Label: "GitHub PR: Open Pull Request Description", Shortcut: ""},
		{ID: "open_prs", Label: "GitHub PR: Focus Pull Requests Explorer", Shortcut: ""},
		{ID: "cycle_theme", Label: "Preferences: Cycle Color Theme (Dark+ / Light+ / HC)", Shortcut: ""},
		{ID: "toggle_flat", Label: "Explorer: Toggle Tree / Flat File List", Shortcut: ""},
		{ID: "toggle_icons", Label: "Preferences: Toggle Unicode / Nerd Font Icons", Shortcut: ""},
		{ID: "help", Label: "Help: Show VS Code Keybindings & Mouse Gestures", Shortcut: "?"},
		{ID: "quit", Label: "Exit ghv", Shortcut: "Ctrl+Q"},
	}

	m := &Model{
		cfg:          opts.Config,
		palette:      p,
		nerdIcons:    nerd,
		source:       opts.Source,
		ghClient:     opts.GitHubClient,
		repo:         opts.Repo,
		prState:      opts.InitialPRState,
		highlighter:  hl,
		patchesCache: make(map[string]string),
		activity: activitybar.Model{
			Active:      opts.InitialView,
			SidebarOpen: true,
		},
		sidebarOpen:  true,
		sidebarWidth: opts.Config.SidebarWidth,
		focus:        focusEditor,
		splitMode:    split,
		ignoreWS:     opts.Config.IgnoreWhitespace,
		fileTree:     sidebar.NewFileTree(isGH, nerd),
		prExplorer:   sidebar.NewPRExplorer(),
		searchPanel:  sidebar.NewSearchPanel(),
		diffEd:       diffeditor.New(hl, split, opts.Config.TabWidth),
		codeEd:       codeeditor.New(hl, opts.Config.TabWidth),
		descTab:      &description.Model{},
		quickInput:   overlays.NewQuickInput(cmds),
		reviewModal:  overlays.NewReviewModal(),
	}

	if opts.Source != nil {
		m.attachSource(opts.Source, opts.OpenDescription)
	}
	return m
}

func (m *Model) attachSource(src model.DiffSource, openDesc bool) {
	m.source = src
	m.tabs = nil
	m.activeTab = 0
	m.patchesCache = make(map[string]string)

	files := src.Files()
	for _, f := range files {
		if f.Patch != "" {
			m.patchesCache[f.Key()] = f.Patch
			if _, exists := m.patchesCache[f.Path]; !exists {
				m.patchesCache[f.Path] = f.Patch
			}
		}
	}

	var commits []model.CommitInfo
	activeCommit := ""
	if ov, ok := src.(model.OverviewSource); ok {
		commits = ov.Commits()
		activeCommit = ov.ActiveCommitSHA()
		pendingCount := 0
		if rv, ok := src.(model.ReviewableSource); ok && rv.PendingReview() != nil {
			pendingCount = rv.PendingReview().CommentCount
		}
		m.descTab.SetData(ov.Metadata(), ov.Checks(), pendingCount)
		failed := 0
		for _, ck := range ov.Checks() {
			if ck.Status == model.CheckFailure {
				failed++
			}
		}
		m.activity.ChecksFailed = failed
		m.activity.PendingCount = pendingCount
	}

	m.fileTree.IsGitHub = src.IsGitHub()
	m.fileTree.SetData(files, commits, activeCommit)

	if src.IsGitHub() && openDesc {
		m.openDescriptionTab()
	}
	if len(files) > 0 {
		m.openFileTab(files[0].Key(), true)
		if openDesc && src.IsGitHub() {
			m.activeTab = 0 // Keep Description active if requested
			m.fileTree.ActivePath = "__DESCRIPTION__"
			m.fileTree.Rebuild()
		}
	} else if src.IsGitHub() {
		m.openDescriptionTab()
	}
}

func (m *Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	if m.ghClient != nil && m.repo.Owner != "" && m.repo.Name != "" {
		m.prExplorer.Loading = true
		cmds = append(cmds, m.fetchPRCategoriesCmd())
	}
	return tea.Batch(cmds...)
}

func (m *Model) fetchPRCategoriesCmd() tea.Cmd {
	client := m.ghClient
	owner, repo, state := m.repo.Owner, m.repo.Name, m.prState
	return func() tea.Msg {
		cats, err := client.FetchPRCategories(context.Background(), owner, repo, state)
		return prCategoriesMsg{cats: cats, err: err}
	}
}

func (m *Model) loadPRCmd(number int) tea.Cmd {
	client := m.ghClient
	owner, repo := m.repo.Owner, m.repo.Name
	return func() tea.Msg {
		prov, err := ghclient.LoadPR(context.Background(), client, owner, repo, number)
		return prLoadedMsg{prov: prov, err: err}
	}
}

func (m *Model) openDescriptionTab() {
	m.codeEd.Close()
	for i, t := range m.tabs {
		if t.IsDescription {
			m.activeTab = i
			m.fileTree.ActivePath = "__DESCRIPTION__"
			m.fileTree.Rebuild()
			return
		}
	}
	m.tabs = append([]EditorTab{{ID: "__DESCRIPTION__", Title: "Description", IsDescription: true, IsPreview: false}}, m.tabs...)
	m.activeTab = 0
	m.fileTree.ActivePath = "__DESCRIPTION__"
	m.fileTree.Rebuild()
}

func (m *Model) findFileEntry(keyOrPath string) (model.FileEntry, bool) {
	if m.source == nil {
		return model.FileEntry{}, false
	}
	files := m.source.Files()
	for _, f := range files {
		if f.Key() == keyOrPath {
			return f, true
		}
	}
	for _, f := range files {
		if f.Path == keyOrPath {
			return f, true
		}
	}
	return model.FileEntry{}, false
}

func (m *Model) openFileTab(entryKey string, pin bool) tea.Cmd {
	// Check if already open in tabs.
	for i := range m.tabs {
		if m.tabs[i].ID == entryKey {
			if pin {
				m.tabs[i].IsPreview = false
			}
			m.activeTab = i
			return m.activateFileInEditor(entryKey)
		}
	}

	title := path.Base(entryKey)
	if entry, ok := m.findFileEntry(entryKey); ok {
		title = path.Base(entry.Path)
		switch entry.Section {
		case "Merge Changes":
			title += " (Conflict)"
		case "Staged Changes":
			title += " (Index)"
		case "Changes":
			title += " (Working Tree)"
		}
	}

	tab := EditorTab{
		ID:        entryKey,
		Title:     title,
		IsPreview: !pin,
	}

	// VS Code Preview Tab semantics: single-click reuses existing preview tab!
	if !pin {
		for i := range m.tabs {
			if m.tabs[i].IsPreview {
				m.tabs[i] = tab
				m.activeTab = i
				return m.activateFileInEditor(entryKey)
			}
		}
	}

	m.tabs = append(m.tabs, tab)
	m.activeTab = len(m.tabs) - 1
	return m.activateFileInEditor(entryKey)
}

func (m *Model) activateFileInEditor(entryKey string) tea.Cmd {
	m.codeEd.Close()
	m.fileTree.ActivePath = entryKey
	m.fileTree.Rebuild()
	if m.source == nil {
		return nil
	}
	entry, hasEntry := m.findFileEntry(entryKey)
	// For conflicted files in Merge Changes, open directly in the built-in conflict editor
	// jumped to the first conflict block so resolution helpers are immediately available.
	if hasEntry && (entry.Section == "Merge Changes" || entry.Status == model.StatusConflicted) {
		if st, ok := m.source.(model.StageableSource); ok {
			absPath := st.ResolveAbsPath(entry.Path)
			if err := m.codeEd.LoadFile(m.source.Subtitle(), entry.Path, absPath, 1); err == nil {
				m.codeEd.JumpNextConflict(m.editorBodyHeight())
				if n := m.codeEd.ConflictCount(); n > 0 {
					m.toastText = fmt.Sprintf("Merge conflict (%d): Alt+1 Current, Alt+2 Incoming, Alt+3 Both, Ctrl+S Save & Resolve", n)
				} else {
					m.toastText = "No conflict markers left — press Ctrl+S to save & mark resolved"
				}
				m.toastErr = false
				return nil
			}
		}
	}
	var threads []model.ReviewThread
	if rv, ok := m.source.(model.ReviewableSource); ok {
		threads = rv.ThreadsForFile(entry.Path)
	}
	if patch, ok := m.patchesCache[entryKey]; ok {
		m.diffEd.SetFile(m.source.Subtitle(), entry, patch, threads, m.source.IsGitHub())
		return nil
	}
	if patch, ok := m.patchesCache[entry.Path]; ok {
		m.diffEd.SetFile(m.source.Subtitle(), entry, patch, threads, m.source.IsGitHub())
		return nil
	}
	// Lazy load patch asynchronously.
	src := m.source
	return func() tea.Msg {
		p, err := src.LoadPatch(context.Background(), entryKey)
		return patchLoadedMsg{path: entryKey, patch: p, err: err}
	}
}

func (m *Model) closeTab(idx int) {
	if idx < 0 || idx >= len(m.tabs) {
		return
	}
	m.tabs = append(m.tabs[:idx], m.tabs[idx+1:]...)
	if len(m.tabs) == 0 {
		m.activeTab = 0
		m.diffEd.Path = ""
		return
	}
	if m.activeTab >= len(m.tabs) {
		m.activeTab = len(m.tabs) - 1
	}
	cur := m.tabs[m.activeTab]
	if cur.IsDescription {
		m.fileTree.ActivePath = "__DESCRIPTION__"
		m.fileTree.Rebuild()
	} else {
		_ = m.activateFileInEditor(cur.ID)
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !m.splitPinned {
			m.splitMode = m.width >= 100
			m.diffEd.SplitMode = m.splitMode
			if m.diffEd.Path != "" {
				m.diffEd.RebuildDoc()
			}
		}
		return m, nil

	case prCategoriesMsg:
		if msg.err != nil {
			m.prExplorer.Loading = false
			m.prExplorer.ErrMsg = msg.err.Error()
		} else {
			m.prExplorer.SetCategories(msg.cats)
		}
		return m, nil

	case prLoadedMsg:
		if msg.err != nil {
			m.toastText = "Error loading PR: " + msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		m.attachSource(msg.prov, true)
		m.activity.Active = activitybar.ViewChanges
		m.toastText = fmt.Sprintf("Opened PR #%d", msg.prov.Metadata().Number)
		m.toastErr = false
		return m, nil

	case patchLoadedMsg:
		if msg.err != nil {
			m.toastText = "Failed to load patch: " + msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		m.patchesCache[msg.path] = msg.patch
		if m.activeTab < len(m.tabs) && m.tabs[m.activeTab].ID == msg.path {
			_ = m.activateFileInEditor(msg.path)
		}
		return m, nil

	case contextExpandedMsg:
		if msg.err != nil {
			m.toastText = "Context expand failed: " + msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		if m.diffEd.Path == msg.path && len(msg.lines) > 0 {
			m.diffEd.ExpandedLines[msg.hunkIdx] = append(msg.lines, m.diffEd.ExpandedLines[msg.hunkIdx]...)
			m.diffEd.RebuildDoc()
		}
		return m, nil

	case commitFilteredMsg:
		if msg.err != nil {
			m.toastText = "Commit filter failed: " + msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		if ov, ok := m.source.(model.OverviewSource); ok {
			m.fileTree.SetData(msg.files, ov.Commits(), ov.ActiveCommitSHA())
		}
		for _, f := range msg.files {
			if f.Patch != "" {
				m.patchesCache[f.Path] = f.Patch
			}
		}
		if len(msg.files) > 0 {
			return m, m.openFileTab(msg.files[0].Path, false)
		}
		return m, nil

	case statusToastMsg:
		m.toastText = msg.text
		m.toastErr = msg.isErr
		if rv, ok := m.source.(model.ReviewableSource); ok {
			if m.diffEd.Path != "" {
				m.diffEd.UpdateThreads(rv.ThreadsForFile(m.diffEd.Path))
			}
			pending := 0
			if pr := rv.PendingReview(); pr != nil {
				pending = pr.CommentCount
			}
			m.activity.PendingCount = pending
			if ov, ok2 := m.source.(model.OverviewSource); ok2 {
				m.descTab.SetData(ov.Metadata(), ov.Checks(), pending)
				m.fileTree.SetData(m.source.Files(), ov.Commits(), ov.ActiveCommitSHA())
			}
		}
		return m, nil

	case gitReloadedMsg:
		if msg.err != nil {
			m.toastText = msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		m.refreshLocalSource()
		m.toastText = msg.toast
		m.toastErr = false
		return m, nil

	case editorFinishedMsg:
		if msg.err != nil {
			m.toastText = "Editor exited with error: " + msg.err.Error()
			m.toastErr = true
			return m, nil
		}
		if st, ok := m.source.(model.StageableSource); ok {
			return m, func() tea.Msg {
				if err := st.Reload(context.Background()); err != nil {
					return gitReloadedMsg{err: err}
				}
				return gitReloadedMsg{toast: "Reloaded diff after editing"}
			}
		}
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Always allow hard quit.
	if key == "ctrl+q" || key == "ctrl+c" {
		return m, tea.Quit
	}

	// 1. Help modal captures Esc / ?
	if m.helpOpen {
		if key == "esc" || key == "?" {
			m.helpOpen = false
		}
		return m, nil
	}

	// 2. Finish Review Modal captures input when open.
	if m.reviewModal.Open {
		switch key {
		case "esc":
			m.reviewModal.Close()
			return m, nil
		case "tab":
			m.reviewModal.NextEvent()
			return m, nil
		case "ctrl+s":
			ev := m.reviewModal.SelectedEvent()
			body := strings.TrimSpace(m.reviewModal.Body.Value())
			m.reviewModal.Close()
			if rv, ok := m.source.(model.ReviewableSource); ok {
				return m, func() tea.Msg {
					if err := rv.SubmitReview(context.Background(), ev, body); err != nil {
						return statusToastMsg{text: "Submit review failed: " + err.Error(), isErr: true}
					}
					return statusToastMsg{text: "Submitted review (" + string(ev) + ")"}
				}
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.reviewModal.Body, cmd = m.reviewModal.Body.Update(msg)
		return m, cmd
	}

	// 3. Unified Quick Input (Ctrl+P / Command Palette >).
	if m.quickInput.Open {
		switch key {
		case "esc":
			m.quickInput.Close()
			return m, nil
		case "up", "ctrl+k":
			m.quickInput.Move(-1)
			return m, nil
		case "down", "ctrl+j":
			m.quickInput.Move(1)
			return m, nil
		case "enter":
			item, ok := m.quickInput.Selected()
			m.quickInput.Close()
			if ok {
				if item.IsCommand {
					return m.executeCommand(item.ID)
				}
				return m, m.openFileTab(item.ID, true)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.quickInput.Input, cmd = m.quickInput.Input.Update(msg)
		m.quickInput.Filter()
		return m, cmd
	}

	// 3b. Built-in In-Terminal Code Editor captures typing, Ctrl+S save, Esc exit.
	if m.codeEd.Open {
		switch key {
		case "f1":
			var files []model.FileEntry
			if m.source != nil {
				files = m.source.Files()
			}
			m.quickInput.Show(files, true)
			return m, nil
		case "ctrl+s":
			return m, m.saveCodeEditorCmd()
		case "esc":
			m.codeEd.Close()
			if st, ok := m.source.(model.StageableSource); ok {
				return m, func() tea.Msg {
					if err := st.Reload(context.Background()); err != nil {
						return gitReloadedMsg{err: err}
					}
					return gitReloadedMsg{toast: "Returned to Diff View"}
				}
			}
			return m, nil
		}
		edW := m.width - activitybar.Width
		if m.sidebarOpen {
			edW -= m.sidebarWidth + 1
		}
		m.codeEd.HandleKey(msg, m.editorBodyHeight(), maxInt(20, edW))
		return m, nil
	}

	// 4. Inline Comment Composer inside Diff Editor.
	if m.diffEd.Composer != diffeditor.ComposerNone {
		switch key {
		case "esc":
			m.diffEd.CloseComposer()
			return m, nil
		case "ctrl+s", "alt+s":
			body := strings.TrimSpace(m.diffEd.ComposerInput.Value())
			asReview := key == "ctrl+s"
			mode := m.diffEd.Composer
			pathStr := m.diffEd.Path
			side := m.diffEd.ComposerSide
			startLn := m.diffEd.ComposerStart
			endLn := m.diffEd.ComposerLine
			replyID := m.diffEd.ReplyThreadID
			m.diffEd.CloseComposer()
			if body == "" {
				return m, nil
			}
			if rv, ok := m.source.(model.ReviewableSource); ok {
				return m, func() tea.Msg {
					if mode == diffeditor.ComposerReply {
						if _, err := rv.ReplyThread(context.Background(), replyID, body); err != nil {
							return statusToastMsg{text: "Reply failed: " + err.Error(), isErr: true}
						}
						return statusToastMsg{text: "Posted thread reply"}
					}
					if _, err := rv.AddComment(context.Background(), pathStr, side, startLn, endLn, body, asReview); err != nil {
						return statusToastMsg{text: "Comment failed: " + err.Error(), isErr: true}
					}
					if asReview {
						return statusToastMsg{text: "Added pending review comment (Ctrl+R to finish)"}
					}
					return statusToastMsg{text: "Added single comment"}
				}
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.diffEd.ComposerInput, cmd = m.diffEd.ComposerInput.Update(msg)
		return m, cmd
	}

	// 5. Floating Find Widget (Ctrl+F) inside Diff Editor.
	if m.diffEd.FindOpen {
		switch key {
		case "esc":
			m.diffEd.FindOpen = false
			m.diffEd.FindInput.Blur()
			return m, nil
		case "enter", "f3":
			m.diffEd.NextFindHit(1, m.editorBodyHeight())
			return m, nil
		case "shift+enter", "shift+f3":
			m.diffEd.NextFindHit(-1, m.editorBodyHeight())
			return m, nil
		case "alt+c":
			m.diffEd.FindCaseSens = !m.diffEd.FindCaseSens
			m.diffEd.RecomputeFind()
			return m, nil
		}
		var cmd tea.Cmd
		m.diffEd.FindInput, cmd = m.diffEd.FindInput.Update(msg)
		m.diffEd.RecomputeFind()
		return m, cmd
	}

	// 6. Search Across Diff sidebar textinput when active & focused.
	if m.focus == focusSidebar && m.sidebarOpen && m.activity.Active == activitybar.ViewSearch {
		switch key {
		case "esc":
			m.focus = focusEditor
			m.searchPanel.Input.Blur()
			return m, nil
		case "down":
			if len(m.searchPanel.Matches) > 0 {
				m.searchPanel.SelectedIdx = (m.searchPanel.SelectedIdx + 1) % len(m.searchPanel.Matches)
			}
			return m, nil
		case "up":
			if len(m.searchPanel.Matches) > 0 {
				m.searchPanel.SelectedIdx = (m.searchPanel.SelectedIdx - 1 + len(m.searchPanel.Matches)) % len(m.searchPanel.Matches)
			}
			return m, nil
		case "enter":
			if m.searchPanel.SelectedIdx >= 0 && m.searchPanel.SelectedIdx < len(m.searchPanel.Matches) {
				hit := m.searchPanel.Matches[m.searchPanel.SelectedIdx]
				cmd := m.openFileTab(hit.Path, true)
				m.diffEd.JumpToLine(hit.LineNum, m.editorBodyHeight())
				m.focus = focusEditor
				return m, cmd
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.searchPanel.Input, cmd = m.searchPanel.Input.Update(msg)
		if m.source != nil {
			m.searchPanel.RunSearch(m.source.Files(), m.patchesCache)
		}
		return m, cmd
	}

	// 7. Global VS Code Workbench Shortcuts.
	switch key {
	case "ctrl+p":
		var files []model.FileEntry
		if m.source != nil {
			files = m.source.Files()
		}
		m.quickInput.Show(files, false)
		return m, nil
	case "f1", "ctrl+shift+p":
		var files []model.FileEntry
		if m.source != nil {
			files = m.source.Files()
		}
		m.quickInput.Show(files, true)
		return m, nil
	case "ctrl+b":
		return m.executeCommand("toggle_sidebar")
	case "ctrl+f", "/":
		return m.executeCommand("find")
	case "ctrl+shift+f":
		return m.executeCommand("search_all")
	case "alt+v":
		return m.executeCommand("toggle_split")
	case "f7", "alt+down":
		return m.executeCommand("next_change")
	case "shift+f7", "alt+up":
		return m.executeCommand("prev_change")
	case "ctrl+w":
		m.closeTab(m.activeTab)
		return m, nil
	case "ctrl+tab":
		if len(m.tabs) > 1 {
			m.activeTab = (m.activeTab + 1) % len(m.tabs)
			cur := m.tabs[m.activeTab]
			if cur.IsDescription {
				m.fileTree.ActivePath = "__DESCRIPTION__"
				m.fileTree.Rebuild()
			} else {
				return m, m.activateFileInEditor(cur.ID)
			}
		}
		return m, nil
	case "ctrl+r":
		return m.executeCommand("submit_review")
	case "ctrl+e":
		return m.executeCommand("edit_file")
	case "alt+m":
		return m.executeCommand("toggle_viewed")
	case "?":
		m.helpOpen = true
		return m, nil
	case "ctrl+1":
		m.sidebarOpen = true
		m.activity.SidebarOpen = true
		m.focus = focusSidebar
		return m, nil
	case "ctrl+2":
		m.focus = focusEditor
		return m, nil
	}

	// 8. Focus-specific navigation (Sidebar vs Editor).
	if m.focus == focusSidebar && m.sidebarOpen {
		return m.handleSidebarKey(key)
	}
	return m.handleEditorKey(key)
}

func (m *Model) handleSidebarKey(key string) (tea.Model, tea.Cmd) {
	bodyH := maxInt(1, m.height-3)
	switch m.activity.Active {
	case activitybar.ViewChanges:
		switch key {
		case "up", "k":
			m.fileTree.Move(-1, bodyH)
		case "down", "j":
			m.fileTree.Move(1, bodyH)
		case "enter", "right":
			row, ok := m.fileTree.SelectedRow()
			if !ok {
				return m, nil
			}
			switch row.Kind {
			case sidebar.NodeDescription:
				m.openDescriptionTab()
				m.focus = focusEditor
			case sidebar.NodeSection:
				m.fileTree.CollapsedSections[row.FullPath] = !m.fileTree.CollapsedSections[row.FullPath]
				m.fileTree.Rebuild()
			case sidebar.NodeDir:
				m.fileTree.CollapsedDirs[row.FullPath] = !m.fileTree.CollapsedDirs[row.FullPath]
				m.fileTree.Rebuild()
			case sidebar.NodeFile:
				m.focus = focusEditor
				return m, m.openFileTab(row.EntryKey, key == "enter")
			case sidebar.NodeCommitsHdr:
				m.fileTree.CommitsOpen = !m.fileTree.CommitsOpen
				m.fileTree.Rebuild()
			case sidebar.NodeAllChanges:
				return m, m.filterCommitCmd("")
			case sidebar.NodeCommit:
				return m, m.filterCommitCmd(row.Commit.SHA)
			}
		case " ":
			row, ok := m.fileTree.SelectedRow()
			if ok && row.Kind == sidebar.NodeFile && row.File != nil {
				if m.source != nil && m.source.IsGitHub() {
					return m, m.toggleFileViewedCmd(row.File.Path, !row.File.Viewed)
				}
				if row.File.Section == "Staged Changes" {
					return m, m.unstageFileCmd(row.File.Path)
				}
				return m, m.stageFileCmd(row.File.Path)
			}
		case "s", "+":
			row, ok := m.fileTree.SelectedRow()
			if ok && row.Kind == sidebar.NodeFile && row.File != nil {
				return m, m.stageFileCmd(row.File.Path)
			}
		case "u", "-":
			row, ok := m.fileTree.SelectedRow()
			if ok && row.Kind == sidebar.NodeFile && row.File != nil {
				return m, m.unstageFileCmd(row.File.Path)
			}
		case "S":
			return m, m.stageAllCmd()
		case "U":
			return m, m.unstageAllCmd()
		case "e":
			row, ok := m.fileTree.SelectedRow()
			if ok && row.Kind == sidebar.NodeFile && row.File != nil {
				return m, m.editFileCmd(row.File.Path, 1)
			}
		}

	case activitybar.ViewPRs:
		switch key {
		case "up", "k":
			m.prExplorer.Move(-1, bodyH)
		case "down", "j":
			m.prExplorer.Move(1, bodyH)
		case "enter":
			row, ok := m.prExplorer.SelectedRow()
			if !ok {
				return m, nil
			}
			if row.IsCategory {
				m.prExplorer.Collapsed[row.Category] = !m.prExplorer.Collapsed[row.Category]
				m.prExplorer.Rebuild()
			} else if row.PR != nil && m.ghClient != nil {
				m.toastText = fmt.Sprintf("Loading PR #%d…", row.PR.Number)
				m.toastErr = false
				return m, m.loadPRCmd(row.PR.Number)
			}
		}

	case activitybar.ViewSettings:
		switch key {
		case "up", "k":
			m.settingsIdx = (m.settingsIdx + 3) % 4
		case "down", "j":
			m.settingsIdx = (m.settingsIdx + 1) % 4
		case "enter", " ":
			return m.triggerSetting(m.settingsIdx)
		}
	}
	return m, nil
}

func (m *Model) handleEditorKey(key string) (tea.Model, tea.Cmd) {
	bodyH := m.editorBodyHeight()

	// If active tab is PR Description, scroll description.
	if m.activeTab < len(m.tabs) && m.tabs[m.activeTab].IsDescription {
		switch key {
		case "up", "k":
			m.descTab.Scroll(-1)
		case "down", "j":
			m.descTab.Scroll(1)
		case "pgup":
			m.descTab.Scroll(-bodyH / 2)
		case "pgdown":
			m.descTab.Scroll(bodyH / 2)
		}
		return m, nil
	}

	switch key {
	case "up", "k":
		m.diffEd.MoveCursor(-1, bodyH)
	case "down", "j":
		m.diffEd.MoveCursor(1, bodyH)
	case "pgup":
		m.diffEd.MoveCursor(-bodyH/2, bodyH)
	case "pgdown":
		m.diffEd.MoveCursor(bodyH/2, bodyH)
	case "home", "g":
		m.diffEd.CursorRow = 0
		m.diffEd.ScrollY = 0
	case "end", "G":
		if m.diffEd.Doc != nil && len(m.diffEd.Doc.Rows) > 0 {
			m.diffEd.CursorRow = len(m.diffEd.Doc.Rows) - 1
			m.diffEd.EnsureCursorVisible(bodyH)
		}
	case "left":
		if m.diffEd.HScroll > 0 {
			m.diffEd.HScroll = maxInt(0, m.diffEd.HScroll-6)
		}
	case "right":
		m.diffEd.HScroll += 6
	case "e":
		if m.diffEd.Path != "" && m.source != nil && !m.source.IsGitHub() {
			ln, _ := m.diffEd.CurrentLineCol()
			return m, m.editFileCmd(m.diffEd.Path, ln)
		}
	case "s":
		if m.diffEd.Path != "" && m.source != nil && !m.source.IsGitHub() {
			return m, m.stageFileCmd(m.diffEd.Path)
		}
	case "u":
		if m.diffEd.Path != "" && m.source != nil && !m.source.IsGitHub() {
			return m, m.unstageFileCmd(m.diffEd.Path)
		}
	case "S":
		if m.source != nil && !m.source.IsGitHub() {
			return m, m.stageAllCmd()
		}
	case "U":
		if m.source != nil && !m.source.IsGitHub() {
			return m, m.unstageAllCmd()
		}
	case "enter", "alt+c":
		if m.diffEd.Doc == nil || m.diffEd.CursorRow >= len(m.diffEd.Doc.Rows) {
			return m, nil
		}
		row := m.diffEd.Doc.Rows[m.diffEd.CursorRow]
		if row.Kind == diff.RowUnchangedBar {
			return m, m.expandUnchangedCmd(row)
		}
		if row.Kind == diff.RowCode && m.source != nil && m.source.IsGitHub() {
			m.diffEd.OpenCommentAtRow(m.diffEd.CursorRow, -1)
			// Pin tab when user starts commenting (VS Code behavior).
			if m.activeTab < len(m.tabs) {
				m.tabs[m.activeTab].IsPreview = false
			}
		}
	case "r":
		if m.diffEd.Doc != nil && m.diffEd.CursorRow < len(m.diffEd.Doc.Rows) {
			row := m.diffEd.Doc.Rows[m.diffEd.CursorRow]
			if row.ThreadID != "" {
				m.diffEd.OpenReply(row.ThreadID, m.diffEd.CursorRow)
			}
		}
	case "c":
		if m.diffEd.Doc != nil && m.diffEd.CursorRow < len(m.diffEd.Doc.Rows) {
			row := m.diffEd.Doc.Rows[m.diffEd.CursorRow]
			if row.ThreadID != "" {
				m.diffEd.CollapsedThreads[row.ThreadID] = !m.diffEd.CollapsedThreads[row.ThreadID]
				m.diffEd.RebuildDoc()
			}
		}
	case "v":
		if m.diffEd.Doc != nil && m.diffEd.CursorRow < len(m.diffEd.Doc.Rows) {
			row := m.diffEd.Doc.Rows[m.diffEd.CursorRow]
			if row.ThreadID != "" {
				if rv, ok := m.source.(model.ReviewableSource); ok {
					target := !row.IsResolved
					id := row.ThreadID
					return m, func() tea.Msg {
						if err := rv.ResolveThread(context.Background(), id, target); err != nil {
							return statusToastMsg{text: "Resolve failed: " + err.Error(), isErr: true}
						}
						if target {
							return statusToastMsg{text: "Resolved review thread"}
						}
						return statusToastMsg{text: "Unresolved review thread"}
					}
				}
			}
		}
	}
	return m, nil
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.quickInput.Open || m.reviewModal.Open || m.helpOpen {
		return m, nil
	}

	actW := activitybar.Width
	sideW := 0
	if m.sidebarOpen {
		sideW = m.sidebarWidth
	}
	editorX := actW + sideW
	if m.sidebarOpen {
		editorX++ // 1-col draggable sash border
	}
	editorW := maxInt(1, m.width-editorX)
	bodyH := m.editorBodyHeight()

	// Handle active drag operations (sidebar sash, split divider, overview ruler, multi-line comment range).
	if m.dragging != dragNone {
		if msg.Action == tea.MouseActionRelease {
			if m.dragging == dragLineRange && m.diffEd.DragStartRow >= 0 && m.diffEd.DragEndRow >= 0 {
				m.diffEd.OpenCommentAtRow(m.diffEd.DragEndRow, m.diffEd.DragStartRow)
			}
			m.diffEd.DragStartRow = -1
			m.diffEd.DragEndRow = -1
			m.dragging = dragNone
			return m, nil
		}
		if msg.Action == tea.MouseActionMotion {
			switch m.dragging {
			case dragSidebarSash:
				newW := msg.X - actW
				if newW >= 18 && newW <= m.width/2 {
					m.sidebarWidth = newW
				}
			case dragSplitDivider:
				relX := msg.X - editorX
				ratio := float64(relX) / float64(maxInt(1, editorW-2))
				if ratio >= 0.25 && ratio <= 0.75 {
					m.diffEd.SplitRatio = ratio
				}
			case dragRuler:
				if m.diffEd.Doc != nil {
					relY := msg.Y - 2
					m.diffEd.ScrollY = diff.RowForRulerClick(relY, bodyH, len(m.diffEd.Doc.Rows), bodyH)
				}
			case dragLineRange:
				relY := msg.Y - 2
				rowIdx := m.diffEd.ScrollY + relY
				if m.diffEd.Doc != nil && rowIdx >= 0 && rowIdx < len(m.diffEd.Doc.Rows) {
					m.diffEd.DragEndRow = rowIdx
				}
			}
		}
		return m, nil
	}

	// Hover-to-scroll mouse wheel (VS Code ergonomics: scrolls whichever pane cursor is over!).
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		if m.sidebarOpen && msg.X >= actW && msg.X < editorX {
			if m.activity.Active == activitybar.ViewChanges {
				m.fileTree.Move(delta, maxInt(1, m.height-3))
			} else if m.activity.Active == activitybar.ViewPRs {
				m.prExplorer.Move(delta, maxInt(1, m.height-3))
			}
			return m, nil
		}
		if m.codeEd.Open {
			m.codeEd.Scroll(delta, bodyH)
		} else if m.activeTab < len(m.tabs) && m.tabs[m.activeTab].IsDescription {
			m.descTab.Scroll(delta)
		} else {
			m.diffEd.Scroll(delta, bodyH)
		}
		return m, nil
	}

	// Hover motion inside Diff Editor updates HoverRow for the blue [+] gutter button.
	if msg.Action == tea.MouseActionMotion {
		if msg.X >= editorX && msg.Y >= 2 && msg.Y < m.height-1 {
			m.diffEd.HoverRow = m.diffEd.ScrollY + (msg.Y - 2)
		} else {
			m.diffEd.HoverRow = -1
		}
		return m, nil
	}

	// Left-click handling across every VS Code workbench region.
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		// 1. Status Bar click (bottom row).
		if msg.Y == m.height-1 {
			if msg.X > m.width-12 {
				return m.executeCommand("cycle_theme")
			}
			if msg.X > m.width-24 {
				return m.executeCommand("toggle_split")
			}
			if m.source != nil && m.source.IsGitHub() && msg.X > 18 && msg.X < 48 {
				return m.executeCommand("submit_review")
			}
			return m, nil
		}

		// 2. Activity Bar click.
		if msg.X < actW {
			if view, ok := m.activity.HitTest(msg.Y); ok {
				if m.sidebarOpen && m.activity.Active == view {
					m.sidebarOpen = false
					m.activity.SidebarOpen = false
				} else {
					m.sidebarOpen = true
					m.activity.SidebarOpen = true
					m.activity.Active = view
					m.focus = focusSidebar
					if view == activitybar.ViewSearch {
						m.searchPanel.Input.Focus()
					}
				}
			}
			return m, nil
		}

		// 3. Draggable Sidebar Sash border.
		if m.sidebarOpen && msg.X == actW+sideW {
			m.dragging = dragSidebarSash
			return m, nil
		}

		// 4. Primary Side Bar click.
		if m.sidebarOpen && msg.X >= actW && msg.X < actW+sideW {
			m.focus = focusSidebar
			relX := msg.X - actW
			return m.handleSidebarClick(relX, msg.Y)
		}

		// 5. Editor Tab Bar click (row 0).
		if msg.X >= editorX && msg.Y == 0 {
			m.focus = focusEditor
			return m.handleTabBarClick(msg.X - editorX)
		}

		// 6. Breadcrumb / Editor Action Toolbar click (row 1).
		if msg.X >= editorX && msg.Y == 1 && m.codeEd.Open {
			relRight := m.width - msg.X
			if m.codeEd.ConflictCount() > 0 {
				// Toolbar: " [Alt+1 Cur] [Alt+2 Inc] [Alt+3 Both] [F7 Next] [Ctrl+S Save] [Esc] "
				switch {
				case relRight <= 7:
					m.codeEd.Close()
					if st, ok := m.source.(model.StageableSource); ok {
						return m, func() tea.Msg {
							if err := st.Reload(context.Background()); err != nil {
								return gitReloadedMsg{err: err}
							}
							return gitReloadedMsg{toast: "Returned to Diff View"}
						}
					}
				case relRight <= 21 && relRight > 7:
					return m, m.saveCodeEditorCmd()
				case relRight <= 31 && relRight > 21:
					m.codeEd.JumpNextConflict(m.editorBodyHeight())
				case relRight <= 44 && relRight > 31:
					if m.codeEd.ResolveActive(diff.AcceptBoth) {
						m.toastText = "Accepted both changes"
						m.toastErr = false
					}
				case relRight <= 56 && relRight > 44:
					if m.codeEd.ResolveActive(diff.AcceptIncoming) {
						m.toastText = "Accepted incoming change"
						m.toastErr = false
					}
				case relRight <= 68 && relRight > 56:
					if m.codeEd.ResolveActive(diff.AcceptCurrent) {
						m.toastText = "Accepted current change"
						m.toastErr = false
					}
				}
				return m, nil
			}
			switch {
			case relRight <= 19:
				m.codeEd.Close()
				if st, ok := m.source.(model.StageableSource); ok {
					return m, func() tea.Msg {
						if err := st.Reload(context.Background()); err != nil {
							return gitReloadedMsg{err: err}
						}
						return gitReloadedMsg{toast: "Returned to Diff View"}
					}
				}
			case relRight <= 33 && relRight > 19:
				m.codeEd.Undo()
			case relRight <= 48 && relRight > 33:
				return m, m.saveCodeEditorCmd()
			}
			return m, nil
		}
		if msg.X >= editorX && msg.Y == 1 && !(m.activeTab < len(m.tabs) && m.tabs[m.activeTab].IsDescription) {
			m.focus = focusEditor
			relRight := m.width - msg.X
			if m.source != nil && m.source.IsGitHub() {
				switch {
				case relRight <= 12:
					return m.executeCommand("toggle_viewed")
				case relRight <= 26 && relRight > 12:
					return m.executeCommand("toggle_ws")
				case relRight <= 34 && relRight > 26:
					return m.executeCommand("next_change")
				case relRight <= 46 && relRight > 34:
					return m.executeCommand("toggle_split")
				}
			} else {
				hasStageBtn := m.diffEd.Section == "Changes" || m.diffEd.Section == "Staged Changes"
				switch {
				case hasStageBtn && relRight <= 12:
					if m.diffEd.Section == "Staged Changes" {
						return m.executeCommand("unstage_file")
					}
					return m.executeCommand("stage_file")
				case hasStageBtn && relRight <= 21 && relRight > 12:
					return m.executeCommand("edit_file")
				case !hasStageBtn && relRight <= 10:
					return m.executeCommand("edit_file")
				case relRight <= 30 && relRight > 21:
					return m.executeCommand("toggle_ws")
				case relRight <= 38 && relRight > 30:
					return m.executeCommand("next_change")
				case relRight <= 50 && relRight > 38:
					return m.executeCommand("toggle_split")
				}
			}
			return m, nil
		}

		// 7. Editor Body click (Built-in Editor cursor, Overview Ruler, Split Divider, Gutter [+], Unchanged Bar).
		if msg.X >= editorX && msg.Y >= 2 && msg.Y < m.height-1 {
			m.focus = focusEditor
			relX := msg.X - editorX
			relY := msg.Y - 2

			if m.codeEd.Open {
				if action := m.codeEd.ClickAt(relX, relY); action != "" {
					m.toastText = "Accepted " + action + " change"
					m.toastErr = false
				}
				return m, nil
			}

			// Overview Ruler click & drag (rightmost 2 cols).
			if relX >= editorW-2 && m.diffEd.Doc != nil {
				m.dragging = dragRuler
				m.diffEd.ScrollY = diff.RowForRulerClick(relY, bodyH, len(m.diffEd.Doc.Rows), bodyH)
				return m, nil
			}

			// Split center divider drag.
			if m.diffEd.SplitMode {
				divX := int(float64(editorW-3) * m.diffEd.SplitRatio)
				if relX >= divX-1 && relX <= divX+1 {
					m.dragging = dragSplitDivider
					return m, nil
				}
			}

			rowIdx := m.diffEd.ScrollY + relY
			if m.diffEd.Doc != nil && rowIdx >= 0 && rowIdx < len(m.diffEd.Doc.Rows) {
				m.diffEd.CursorRow = rowIdx
				row := m.diffEd.Doc.Rows[rowIdx]
				if row.Kind == diff.RowUnchangedBar {
					return m, m.expandUnchangedCmd(row)
				}
				// Click gutter [+] (or right-pane gutter in Split mode) starts single/drag-range comment!
				if row.Kind == diff.RowCode && m.source != nil && m.source.IsGitHub() {
					divX := int(float64(editorW-3) * m.diffEd.SplitRatio)
					inLeftGutter := relX <= 6
					inRightGutter := m.diffEd.SplitMode && relX >= divX+1 && relX <= divX+7
					if inLeftGutter || inRightGutter {
						m.diffEd.DragStartRow = rowIdx
						m.diffEd.DragEndRow = rowIdx
						m.dragging = dragLineRange
						return m, nil
					}
				}
			}
		}
	}

	return m, nil
}

func (m *Model) handleSidebarClick(relX, y int) (tea.Model, tea.Cmd) {
	switch m.activity.Active {
	case activitybar.ViewChanges:
		if y == 0 {
			// Header buttons: Flat/Tree toggle or Collapse All
			if relX >= m.sidebarWidth-3 {
				m.fileTree.CollapseAll()
			} else if relX >= m.sidebarWidth-6 {
				m.fileTree.FlatMode = !m.fileTree.FlatMode
				m.fileTree.Rebuild()
			}
			return m, nil
		}
		if y < 2 {
			return m, nil
		}
		rowIdx := m.fileTree.ScrollY + (y - 2)
		if rowIdx < 0 || rowIdx >= len(m.fileTree.Rows) {
			return m, nil
		}
		m.fileTree.SelectedIdx = rowIdx
		row := m.fileTree.Rows[rowIdx]
		now := time.Now()
		isDoubleClick := rowIdx == m.lastClickRow && now.Sub(m.lastClickAt) < 400*time.Millisecond
		m.lastClickAt = now
		m.lastClickRow = rowIdx

		switch row.Kind {
		case sidebar.NodeDescription:
			m.openDescriptionTab()
		case sidebar.NodeSection:
			m.fileTree.CollapsedSections[row.FullPath] = !m.fileTree.CollapsedSections[row.FullPath]
			m.fileTree.Rebuild()
		case sidebar.NodeDir:
			m.fileTree.CollapsedDirs[row.FullPath] = !m.fileTree.CollapsedDirs[row.FullPath]
			m.fileTree.Rebuild()
		case sidebar.NodeFile:
			// Clicking the [✓] checkbox region toggles Viewed state directly!
			chkStart := 1 + row.Depth*2
			if m.source != nil && m.source.IsGitHub() && relX >= chkStart && relX <= chkStart+3 && row.File != nil {
				return m, m.toggleFileViewedCmd(row.File.Path, !row.File.Viewed)
			}
			return m, m.openFileTab(row.EntryKey, isDoubleClick)
		case sidebar.NodeCommitsHdr:
			m.fileTree.CommitsOpen = !m.fileTree.CommitsOpen
			m.fileTree.Rebuild()
		case sidebar.NodeAllChanges:
			return m, m.filterCommitCmd("")
		case sidebar.NodeCommit:
			return m, m.filterCommitCmd(row.Commit.SHA)
		}

	case activitybar.ViewPRs:
		if y < 1 {
			return m, nil
		}
		rowIdx := m.prExplorer.ScrollY + (y - 1)
		if rowIdx >= 0 && rowIdx < len(m.prExplorer.Rows) {
			m.prExplorer.SelectedIdx = rowIdx
			row := m.prExplorer.Rows[rowIdx]
			if row.IsCategory {
				m.prExplorer.Collapsed[row.Category] = !m.prExplorer.Collapsed[row.Category]
				m.prExplorer.Rebuild()
			} else if row.PR != nil && m.ghClient != nil {
				m.toastText = fmt.Sprintf("Loading PR #%d…", row.PR.Number)
				m.toastErr = false
				return m, m.loadPRCmd(row.PR.Number)
			}
		}

	case activitybar.ViewSettings:
		if y >= 1 && y <= 4 {
			m.settingsIdx = y - 1
			return m.triggerSetting(m.settingsIdx)
		}
	}
	return m, nil
}

func (m *Model) handleTabBarClick(relX int) (tea.Model, tea.Cmd) {
	x := 0
	for i, t := range m.tabs {
		tabText := fmt.Sprintf(" %s × ", t.Title)
		tw := len([]rune(tabText)) + 1
		if relX >= x && relX < x+tw {
			// Clicking on the '×' closes the tab.
			if relX >= x+tw-4 {
				m.closeTab(i)
				return m, nil
			}
			m.activeTab = i
			if t.IsDescription {
				m.fileTree.ActivePath = "__DESCRIPTION__"
				m.fileTree.Rebuild()
				return m, nil
			}
			return m, m.activateFileInEditor(t.ID)
		}
		x += tw
	}
	return m, nil
}

func (m *Model) executeCommand(id string) (tea.Model, tea.Cmd) {
	switch id {
	case "toggle_split":
		m.splitPinned = true
		m.splitMode = !m.splitMode
		m.diffEd.SplitMode = m.splitMode
		if m.diffEd.Path != "" {
			m.diffEd.RebuildDoc()
		}
	case "toggle_sidebar":
		m.sidebarOpen = !m.sidebarOpen
		m.activity.SidebarOpen = m.sidebarOpen
	case "toggle_ws":
		m.ignoreWS = !m.ignoreWS
		m.diffEd.IgnoreWhitespace = m.ignoreWS
		if m.diffEd.Path != "" {
			m.diffEd.RebuildDoc()
		}
	case "toggle_viewed":
		if m.diffEd.Path != "" {
			return m, m.toggleFileViewedCmd(m.diffEd.Path, !m.diffEd.Viewed)
		}
	case "stage_file":
		if m.diffEd.Path != "" {
			return m, m.stageFileCmd(m.diffEd.Path)
		}
	case "unstage_file":
		if m.diffEd.Path != "" {
			return m, m.unstageFileCmd(m.diffEd.Path)
		}
	case "stage_all":
		return m, m.stageAllCmd()
	case "unstage_all":
		return m, m.unstageAllCmd()
	case "edit_file":
		if m.diffEd.Path != "" {
			ln, _ := m.diffEd.CurrentLineCol()
			return m, m.editFileCmd(m.diffEd.Path, ln)
		}
	case "conflict_current":
		if m.codeEd.Open && m.codeEd.ResolveActive(diff.AcceptCurrent) {
			m.toastText = "Accepted current change"
			m.toastErr = false
		}
	case "conflict_incoming":
		if m.codeEd.Open && m.codeEd.ResolveActive(diff.AcceptIncoming) {
			m.toastText = "Accepted incoming change"
			m.toastErr = false
		}
	case "conflict_both":
		if m.codeEd.Open && m.codeEd.ResolveActive(diff.AcceptBoth) {
			m.toastText = "Accepted both changes"
			m.toastErr = false
		}
	case "conflict_all_current":
		if m.codeEd.Open {
			if n := m.codeEd.ResolveAll(diff.AcceptCurrent); n > 0 {
				m.toastText = fmt.Sprintf("Accepted current change for all %d conflicts", n)
				m.toastErr = false
			}
		}
	case "conflict_all_incoming":
		if m.codeEd.Open {
			if n := m.codeEd.ResolveAll(diff.AcceptIncoming); n > 0 {
				m.toastText = fmt.Sprintf("Accepted incoming change for all %d conflicts", n)
				m.toastErr = false
			}
		}
	case "conflict_next":
		if m.codeEd.Open {
			m.codeEd.JumpNextConflict(m.editorBodyHeight())
		}
	case "conflict_prev":
		if m.codeEd.Open {
			m.codeEd.JumpPrevConflict(m.editorBodyHeight())
		}
	case "next_change":
		m.diffEd.JumpNextChange(m.editorBodyHeight())
	case "prev_change":
		m.diffEd.JumpPrevChange(m.editorBodyHeight())
	case "find":
		m.diffEd.FindOpen = true
		m.diffEd.FindInput.Focus()
		m.diffEd.RecomputeFind()
	case "search_all":
		m.sidebarOpen = true
		m.activity.SidebarOpen = true
		m.activity.Active = activitybar.ViewSearch
		m.focus = focusSidebar
		m.searchPanel.Input.Focus()
	case "submit_review":
		if rv, ok := m.source.(model.ReviewableSource); ok {
			pending := 0
			if pr := rv.PendingReview(); pr != nil {
				pending = pr.CommentCount
			}
			m.reviewModal.Show(pending)
		} else {
			m.toastText = "Submit Review is only available on GitHub Pull Requests"
			m.toastErr = false
		}
	case "open_desc":
		if m.source != nil && m.source.IsGitHub() {
			m.openDescriptionTab()
		}
	case "open_prs":
		m.sidebarOpen = true
		m.activity.SidebarOpen = true
		m.activity.Active = activitybar.ViewPRs
		m.focus = focusSidebar
	case "cycle_theme":
		m.palette = theme.NextTheme(m.palette.Name)
		m.highlighter.SetStyle(m.palette.ChromaStyle)
		m.toastText = "Theme switched to " + m.palette.Name
		m.toastErr = false
	case "toggle_flat":
		m.fileTree.FlatMode = !m.fileTree.FlatMode
		m.fileTree.Rebuild()
	case "toggle_icons":
		m.nerdIcons = !m.nerdIcons
		m.fileTree.NerdIcons = m.nerdIcons
	case "help":
		m.helpOpen = true
	case "quit":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) triggerSetting(idx int) (tea.Model, tea.Cmd) {
	switch idx {
	case 0:
		return m.executeCommand("cycle_theme")
	case 1:
		return m.executeCommand("toggle_split")
	case 2:
		return m.executeCommand("toggle_ws")
	case 3:
		return m.executeCommand("toggle_icons")
	}
	return m, nil
}

func (m *Model) toggleFileViewedCmd(filePath string, viewed bool) tea.Cmd {
	rv, ok := m.source.(model.ReviewableSource)
	if !ok {
		return nil
	}
	if m.diffEd.Path == filePath {
		m.diffEd.Viewed = viewed
	}
	return func() tea.Msg {
		if err := rv.ToggleViewed(context.Background(), filePath, viewed); err != nil {
			return statusToastMsg{text: "Failed to update viewed state: " + err.Error(), isErr: true}
		}
		if viewed {
			return statusToastMsg{text: "Marked " + path.Base(filePath) + " as viewed"}
		}
		return statusToastMsg{text: "Unmarked " + path.Base(filePath) + " as viewed"}
	}
}

func (m *Model) filterCommitCmd(sha string) tea.Cmd {
	ov, ok := m.source.(model.OverviewSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		files, err := ov.FilterByCommit(context.Background(), sha)
		return commitFilteredMsg{files: files, err: err}
	}
}

func (m *Model) expandUnchangedCmd(row diff.VirtualRow) tea.Cmd {
	if m.source == nil || row.GapEndNew < row.GapStartNew {
		return nil
	}
	startNew := maxInt(row.GapStartNew, row.GapEndNew-19)
	endNew := row.GapEndNew
	startOld := maxInt(1, row.GapEndOld-(endNew-startNew))
	src := m.source
	p := m.diffEd.Path
	hIdx := row.HunkIndex
	return func() tea.Msg {
		rawLines, err := src.LoadFileLines(context.Background(), p, model.SideRight, startNew, endNew)
		if err != nil {
			return contextExpandedMsg{path: p, hunkIdx: hIdx, err: err}
		}
		out := make([]model.DiffLine, len(rawLines))
		for i, txt := range rawLines {
			out[i] = model.DiffLine{
				Kind:    model.LineContext,
				OldNum:  startOld + i,
				NewNum:  startNew + i,
				Content: txt,
			}
		}
		return contextExpandedMsg{path: p, hunkIdx: hIdx, lines: out}
	}
}

func (m *Model) editorBodyHeight() int {
	// Total height minus: TabBar (1), BreadcrumbBar (1), StatusBar (1)
	return maxInt(1, m.height-3)
}

// View renders the entire VS Code Workbench layout.
func (m *Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	p := m.palette
	mainH := maxInt(1, m.height-1) // Reserve bottom row for VS Code Status Bar

	// 1. Far-left Activity Bar.
	actStr := m.activity.Render(p, mainH)

	// 2. Primary Side Bar + Draggable 1-col Sash Border.
	sideStr := ""
	sashStr := ""
	sideW := 0
	if m.sidebarOpen {
		sideW = minInt(m.sidebarWidth, maxInt(18, m.width/2))
		switch m.activity.Active {
		case activitybar.ViewChanges:
			title := "CHANGES"
			if m.source != nil {
				title = m.source.Title()
			}
			sideStr = m.fileTree.Render(p, title, sideW, mainH, m.focus == focusSidebar)
		case activitybar.ViewPRs:
			sideStr = m.prExplorer.Render(p, sideW, mainH, m.focus == focusSidebar)
		case activitybar.ViewSearch:
			sideStr = m.searchPanel.Render(p, sideW, mainH, m.focus == focusSidebar)
		case activitybar.ViewChecks:
			var checks []model.CheckRun
			if ov, ok := m.source.(model.OverviewSource); ok {
				checks = ov.Checks()
			}
			sideStr = sidebar.RenderChecksPanel(p, checks, sideW, mainH)
		case activitybar.ViewSettings:
			sideStr = sidebar.RenderSettingsPanel(p, m.splitMode, m.ignoreWS, m.nerdIcons, m.settingsIdx, sideW, mainH)
		}
		borderCol := lipgloss.Color(p.SidebarBorder)
		if m.dragging == dragSidebarSash {
			borderCol = lipgloss.Color(p.AccentBlue)
		}
		sashLines := make([]string, mainH)
		bar := lipgloss.NewStyle().Background(lipgloss.Color(p.EditorBG)).Foreground(borderCol).Render("│")
		for i := range sashLines {
			sashLines[i] = bar
		}
		sashStr = strings.Join(sashLines, "\n")
	}

	// 3. Editor Area (Tab Bar + Active Editor Body).
	editorW := m.width - activitybar.Width - sideW
	if m.sidebarOpen {
		editorW--
	}
	if editorW < 10 {
		editorW = 10
	}

	tabBar := m.renderTabBar(p, editorW)
	var editorBody string
	if m.codeEd.Open {
		editorBody = m.codeEd.Render(p, editorW, maxInt(1, mainH-1))
	} else if m.activeTab < len(m.tabs) && m.tabs[m.activeTab].IsDescription {
		editorBody = m.descTab.Render(p, editorW, maxInt(1, mainH-1))
	} else {
		editorBody = m.diffEd.Render(p, editorW, maxInt(1, mainH-1))
	}
	editorStr := tabBar + "\n" + editorBody

	var mainRow string
	if m.sidebarOpen {
		mainRow = lipgloss.JoinHorizontal(lipgloss.Top, actStr, sideStr, sashStr, editorStr)
	} else {
		mainRow = lipgloss.JoinHorizontal(lipgloss.Top, actStr, editorStr)
	}

	// 4. Iconic VS Code Status Bar (bottom row).
	statusBar := m.renderStatusBar(p, m.width)
	base := mainRow + "\n" + statusBar

	// 5. Floating Overlays (Quick Input / Finish Review / Help).
	if m.quickInput.Open {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Top, "\n"+m.quickInput.Render(p, m.width),
			lipgloss.WithWhitespaceBackground(lipgloss.Color(p.EditorBG)))
	}
	if m.reviewModal.Open {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.reviewModal.Render(p, m.width),
			lipgloss.WithWhitespaceBackground(lipgloss.Color(p.EditorBG)))
	}
	if m.helpOpen {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, overlays.RenderHelpModal(p, m.width),
			lipgloss.WithWhitespaceBackground(lipgloss.Color(p.EditorBG)))
	}

	return base
}

func (m *Model) renderTabBar(p theme.Palette, w int) string {
	barBG := lipgloss.Color(p.TabBarBG)
	if len(m.tabs) == 0 {
		return lipgloss.NewStyle().Background(barBG).Width(w).Render("")
	}
	var parts []string
	used := 0
	for i, t := range m.tabs {
		bg := lipgloss.Color(p.TabInactiveBG)
		fg := lipgloss.Color(p.TabInactiveFG)
		if i == m.activeTab {
			bg = lipgloss.Color(p.TabActiveBG)
			fg = lipgloss.Color(p.TabActiveFG)
		}
		st := lipgloss.NewStyle().Background(bg).Foreground(fg)
		if t.IsPreview {
			st = st.Italic(true)
		}
		if i == m.activeTab {
			st = st.Bold(true)
		}
		lbl := fmt.Sprintf(" %s × ", t.Title)
		if used+len([]rune(lbl)) > w {
			break
		}
		parts = append(parts, st.Render(lbl))
		parts = append(parts, lipgloss.NewStyle().Background(barBG).Foreground(lipgloss.Color(p.SidebarBorder)).Render("│"))
		used += len([]rune(lbl)) + 1
	}
	row := strings.Join(parts, "")
	if used < w {
		row += lipgloss.NewStyle().Background(barBG).Width(w - used).Render("")
	}
	return row
}

func (m *Model) renderStatusBar(p theme.Palette, w int) string {
	bg := lipgloss.Color(p.StatusBarLocalBG)
	if m.source != nil && m.source.IsGitHub() {
		bg = lipgloss.Color(p.StatusBarPRBG)
	}
	fg := lipgloss.Color(p.StatusBarFG)

	branch := "local"
	if m.source != nil && m.source.BranchLabel() != "" {
		branch = m.source.BranchLabel()
	}
	left := " ⎇ " + branch
	if m.activity.PendingCount > 0 {
		left += fmt.Sprintf("   💬 %d Pending (Ctrl+R)", m.activity.PendingCount)
	}
	if m.toastText != "" {
		left += "   • " + m.toastText
	}

	ln, col := m.diffEd.CurrentLineCol()
	modeStr := "Split"
	if m.codeEd.Open {
		ln = m.codeEd.CursorRow + 1
		col = m.codeEd.CursorCol + 1
		modeStr = "EDIT"
	} else if !m.splitMode {
		modeStr = "Inline"
	}
	lang := "Plain Text"
	if m.diffEd.Path != "" {
		lang = diff.LanguageForFile(m.diffEd.Path)
	}
	right := fmt.Sprintf("Ln %d, Col %d   Spaces: %d   %s   %s   %s ", ln, col, m.cfg.TabWidth, lang, modeStr, p.Name)

	availLeft := w - len([]rune(right)) - 2
	if availLeft < 8 {
		availLeft = 8
	}
	leftRunes := []rune(left)
	if len(leftRunes) > availLeft {
		left = string(leftRunes[:availLeft-1]) + "…"
	}
	gap := maxInt(1, w-len([]rune(left))-len([]rune(right)))
	return lipgloss.NewStyle().Background(bg).Foreground(fg).Width(w).Render(left + strings.Repeat(" ", gap) + right)
}

func (m *Model) stageFileCmd(relPath string) tea.Cmd {
	st, ok := m.source.(model.StageableSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		if data, err := os.ReadFile(st.ResolveAbsPath(relPath)); err == nil {
			if n := diff.CountConflicts(string(data)); n > 0 {
				return gitReloadedMsg{err: fmt.Errorf("cannot stage %s: %d unresolved merge conflict(s) remain — press e to resolve", path.Base(relPath), n)}
			}
		}
		if err := st.StageFile(context.Background(), relPath); err != nil {
			return gitReloadedMsg{err: err}
		}
		return gitReloadedMsg{toast: "Staged " + path.Base(relPath)}
	}
}

func (m *Model) saveCodeEditorCmd() tea.Cmd {
	if err := m.codeEd.Save(); err != nil {
		m.toastText = "Save failed: " + err.Error()
		m.toastErr = true
		return nil
	}
	relPath := m.codeEd.RelPath
	remaining := m.codeEd.ConflictCount()
	entry, hasEntry := m.findFileEntry("Merge Changes\x00" + relPath)
	isMergeFile := hasEntry && entry.Section == "Merge Changes"

	st, ok := m.source.(model.StageableSource)
	if !ok {
		m.toastText = "Saved " + path.Base(relPath)
		m.toastErr = false
		return nil
	}

	if isMergeFile && remaining == 0 {
		return func() tea.Msg {
			if err := st.StageFile(context.Background(), relPath); err != nil {
				return gitReloadedMsg{err: err}
			}
			return gitReloadedMsg{toast: "Resolved & staged " + path.Base(relPath)}
		}
	}

	toast := "Saved " + path.Base(relPath)
	if remaining > 0 {
		toast = fmt.Sprintf("Saved %s (%d conflict(s) remaining)", path.Base(relPath), remaining)
	}
	return func() tea.Msg {
		if err := st.Reload(context.Background()); err != nil {
			return gitReloadedMsg{err: err}
		}
		return gitReloadedMsg{toast: toast}
	}
}

func (m *Model) unstageFileCmd(relPath string) tea.Cmd {
	st, ok := m.source.(model.StageableSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		if err := st.UnstageFile(context.Background(), relPath); err != nil {
			return gitReloadedMsg{err: err}
		}
		return gitReloadedMsg{toast: "Unstaged " + path.Base(relPath)}
	}
}

func (m *Model) stageAllCmd() tea.Cmd {
	st, ok := m.source.(model.StageableSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		if err := st.StageAll(context.Background()); err != nil {
			return gitReloadedMsg{err: err}
		}
		return gitReloadedMsg{toast: "Staged all changes"}
	}
}

func (m *Model) unstageAllCmd() tea.Cmd {
	st, ok := m.source.(model.StageableSource)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		if err := st.UnstageAll(context.Background()); err != nil {
			return gitReloadedMsg{err: err}
		}
		return gitReloadedMsg{toast: "Unstaged all changes"}
	}
}

func (m *Model) editFileCmd(relPath string, lineNum int) tea.Cmd {
	st, ok := m.source.(model.StageableSource)
	if !ok {
		m.toastText = "Editing is only supported for local git files"
		m.toastErr = false
		return nil
	}
	absPath := st.ResolveAbsPath(relPath)
	repoLbl := ""
	if m.source != nil {
		repoLbl = m.source.Subtitle()
	}
	if err := m.codeEd.LoadFile(repoLbl, relPath, absPath, lineNum); err != nil {
		m.toastText = "Cannot open file for editing: " + err.Error()
		m.toastErr = true
		return nil
	}
	m.focus = focusEditor
	m.toastText = "Editing " + path.Base(relPath) + " (Ctrl+S Save, Esc Back to Diff)"
	m.toastErr = false
	return nil
}

func (m *Model) refreshLocalSource() {
	if m.source == nil {
		return
	}
	files := m.source.Files()
	m.patchesCache = make(map[string]string, len(files)*2)
	for _, f := range files {
		if f.Patch != "" {
			m.patchesCache[f.Key()] = f.Patch
			if _, exists := m.patchesCache[f.Path]; !exists {
				m.patchesCache[f.Path] = f.Patch
			}
		}
	}
	m.fileTree.SetData(files, nil, "")

	// Re-activate current tab if it still exists, else select the first available file.
	if m.activeTab < len(m.tabs) {
		curID := m.tabs[m.activeTab].ID
		if entry, ok := m.findFileEntry(curID); ok {
			m.tabs[m.activeTab].ID = entry.Key()
			title := path.Base(entry.Path)
			switch entry.Section {
			case "Staged Changes":
				title += " (Index)"
			case "Changes":
				title += " (Working Tree)"
			}
			m.tabs[m.activeTab].Title = title
			_ = m.activateFileInEditor(entry.Key())
			return
		}
	}
	if len(files) > 0 {
		m.tabs = nil
		m.activeTab = 0
		_ = m.openFileTab(files[0].Key(), true)
	} else {
		m.tabs = nil
		m.activeTab = 0
		m.diffEd.Path = ""
	}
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
