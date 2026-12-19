package workbench

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dhanush/github-viewer/internal/config"
	"github.com/dhanush/github-viewer/internal/model"
)

type fakeSource struct {
	files []model.FileEntry
}

func (f *fakeSource) Title() string        { return "Test Diff" }
func (f *fakeSource) Subtitle() string     { return "repo" }
func (f *fakeSource) IsGitHub() bool       { return false }
func (f *fakeSource) BranchLabel() string  { return "main" }
func (f *fakeSource) Files() []model.FileEntry { return f.files }
func (f *fakeSource) LoadPatch(_ context.Context, path string) (string, error) {
	return "diff --git a/" + path + " b/" + path + "\n--- a/" + path + "\n+++ b/" + path + "\n@@ -1,1 +1,1 @@\n-old\n+new\n", nil
}
func (f *fakeSource) LoadFileLines(_ context.Context, _ string, _ model.DiffSide, _, _ int) ([]string, error) {
	return nil, nil
}

func TestPreviewVsPinnedTabsAndRender(t *testing.T) {
	src := &fakeSource{
		files: []model.FileEntry{
			{Path: "a.go", Status: model.StatusModified, Additions: 1, Deletions: 1},
			{Path: "b.go", Status: model.StatusModified, Additions: 1, Deletions: 1},
			{Path: "c.go", Status: model.StatusModified, Additions: 1, Deletions: 1},
		},
	}

	m := New(Options{
		Config: config.Default(),
		Source: src,
	})
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	// Initial file a.go is pinned (tab 0).
	if len(m.tabs) != 1 || m.tabs[0].IsPreview {
		t.Fatalf("expected 1 pinned tab for a.go, got %+v", m.tabs)
	}

	// Single-clicking b.go opens a Preview tab.
	m.openFileTab("b.go", false)
	if len(m.tabs) != 2 || !m.tabs[1].IsPreview {
		t.Fatalf("expected b.go to open as preview tab, got %+v", m.tabs)
	}

	// Single-clicking c.go replaces the Preview tab (exact VS Code behavior!).
	m.openFileTab("c.go", false)
	if len(m.tabs) != 2 || m.tabs[1].ID != "c.go" || !m.tabs[1].IsPreview {
		t.Fatalf("expected c.go to reuse preview tab, got %+v", m.tabs)
	}

	// Double-clicking c.go pins it.
	m.openFileTab("c.go", true)
	if m.tabs[1].IsPreview {
		t.Fatalf("expected c.go tab to be pinned")
	}

	// Verify full workbench renders without panic.
	view := m.View()
	if len(view) == 0 {
		t.Fatalf("expected non-empty rendered workbench view")
	}
}
