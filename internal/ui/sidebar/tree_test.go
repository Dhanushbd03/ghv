package sidebar

import (
	"testing"

	"github.com/dhanush/github-viewer/internal/model"
)

func TestCompactFolderTreeAndViewedCounts(t *testing.T) {
	ft := NewFileTree(true, false)
	ft.SetData([]model.FileEntry{
		{Path: "internal/ui/sidebar/tree.go", Status: model.StatusAdded, Additions: 100, Viewed: true},
		{Path: "internal/ui/sidebar/panels.go", Status: model.StatusModified, Additions: 20, Deletions: 5, Viewed: false},
		{Path: "README.md", Status: model.StatusModified, Additions: 2, Deletions: 1, Viewed: true},
	}, nil, "")

	viewed, total := ft.ViewedCounts()
	if viewed != 2 || total != 3 {
		t.Fatalf("expected 2/3 viewed, got %d/%d", viewed, total)
	}

	// Row 0 should be Description (GitHub mode), Row 1 should be compacted folder "internal/ui/sidebar"
	if len(ft.Rows) < 2 {
		t.Fatalf("expected at least 2 rows, got %d", len(ft.Rows))
	}
	if ft.Rows[0].Kind != NodeDescription {
		t.Fatalf("expected row 0 to be Description, got %v", ft.Rows[0].Kind)
	}
	if ft.Rows[1].Kind != NodeDir || ft.Rows[1].Label != "internal/ui/sidebar" {
		t.Fatalf("expected compacted folder 'internal/ui/sidebar', got %+v", ft.Rows[1])
	}
}

func TestStagedAndUnstagedSections(t *testing.T) {
	ft := NewFileTree(false, false)
	ft.SetData([]model.FileEntry{
		{Path: "a.go", Section: "Changes", Status: model.StatusModified, Additions: 2},
		{Path: "a.go", Section: "Staged Changes", Status: model.StatusModified, Additions: 1},
		{Path: "new.go", Section: "Changes", Status: model.StatusUntracked, Additions: 5},
	}, nil, "")

	// Expect Staged Changes header first, then its file, then Changes header, then its 2 files.
	if len(ft.Rows) != 5 {
		t.Fatalf("expected 5 rows (2 headers + 3 files), got %d: %+v", len(ft.Rows), ft.Rows)
	}
	if ft.Rows[0].Kind != NodeSection || ft.Rows[0].FullPath != "Staged Changes" {
		t.Fatalf("expected row 0 to be Staged Changes section, got %+v", ft.Rows[0])
	}
	if ft.Rows[2].Kind != NodeSection || ft.Rows[2].FullPath != "Changes" {
		t.Fatalf("expected row 2 to be Changes section, got %+v", ft.Rows[2])
	}
}
