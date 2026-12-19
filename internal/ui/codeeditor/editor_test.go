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
