package codeeditor

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dhanush/github-viewer/internal/diff"
	"github.com/dhanush/github-viewer/internal/theme"
)

func TestBuiltInEditorEditUndoSave(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "demo.go")
	if err := os.WriteFile(fp, []byte("package main\n\nfunc main() {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	hl := diff.NewHighlighter("onedark", 256)
	ed := New(hl, 4)
	if err := ed.LoadFile("repo", "demo.go", fp, 3); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if ed.CursorRow != 2 {
		t.Fatalf("expected cursor at line 3 (row 2), got %d", ed.CursorRow)
	}

	// Move to end of line 3, press enter, type a comment, then save.
	ed.HandleKey(tea.KeyMsg{Type: tea.KeyEnd}, 20, 80)
	ed.HandleKey(tea.KeyMsg{Type: tea.KeyEnter}, 20, 80)
	ed.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("// edited in ghv")}, 20, 80)
	if !ed.Dirty {
		t.Fatalf("expected editor to be dirty after typing")
	}

	if err := ed.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if ed.Dirty {
		t.Fatalf("expected dirty flag cleared after Save")
	}

	got, _ := os.ReadFile(fp)
	want := "package main\n\nfunc main() {\n// edited in ghv\n}\n"
	if string(got) != want {
		t.Fatalf("file content mismatch:\ngot:\n%q\nwant:\n%q", string(got), want)
	}

	// Verify Undo + Render.
	if !ed.Undo() {
		t.Fatalf("expected Undo to succeed")
	}
	out := ed.Render(theme.DarkPlus(), 80, 20)
	if len(out) == 0 {
		t.Fatalf("expected non-empty rendered editor view")
	}
}

func TestBuiltInEditorConflictResolutionHelpers(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "conflict.go")
	src := "package main\n<<<<<<< HEAD\nconst x = 1\n=======\nconst x = 2\n>>>>>>> feat\n"
	if err := os.WriteFile(fp, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	hl := diff.NewHighlighter("onedark", 256)
	ed := New(hl, 4)
	if err := ed.LoadFile("repo", "conflict.go", fp, 1); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if ed.ConflictCount() != 1 {
		t.Fatalf("expected 1 conflict, got %d", ed.ConflictCount())
	}

	if !ed.JumpNextConflict(20) || ed.CursorRow != 1 {
		t.Fatalf("expected JumpNextConflict to land on row 1, got %d", ed.CursorRow)
	}

	// Resolve with AcceptIncoming via ResolveActive, verify 0 conflicts remain, then Undo restores it.
	if !ed.ResolveActive(diff.AcceptIncoming) {
		t.Fatalf("expected ResolveActive to succeed")
	}
	if ed.ConflictCount() != 0 {
		t.Fatalf("expected 0 conflicts after resolve, got %d", ed.ConflictCount())
	}
	if err := ed.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, _ := os.ReadFile(fp)
	want := "package main\nconst x = 2\n"
	if string(got) != want {
		t.Fatalf("saved content = %q, want %q", string(got), want)
	}

	if !ed.Undo() || ed.ConflictCount() != 1 {
		t.Fatalf("expected Undo to restore 1 conflict, got %d", ed.ConflictCount())
	}
	out := ed.Render(theme.DarkPlus(), 100, 20)
	if len(out) == 0 {
		t.Fatalf("expected non-empty conflict render")
	}
}
