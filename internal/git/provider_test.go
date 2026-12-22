package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/dhanush/github-viewer/internal/model"
)

func TestGitProviderWorkingTreeAndShow(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	run("init")
	p := filepath.Join(dir, "hello.go")
	_ = os.WriteFile(p, []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"), 0o644)
	run("add", "hello.go")
	run("commit", "-m", "init commit")

	// Stage a change to staged.go, modify hello.go unstaged, and create an untracked file.
	stagedPath := filepath.Join(dir, "staged.go")
	_ = os.WriteFile(stagedPath, []byte("package main\nvar x = 1\n"), 0o644)
	run("add", "staged.go")
	_ = os.WriteFile(p, []byte("package main\n\nfunc main() {\n\tprintln(\"hello vscode\")\n}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "newfile.txt"), []byte("untracked line\n"), 0o644)

	ctx := context.Background()
	prov, err := NewDiffProvider(ctx, dir, nil)
	if err != nil {
		t.Fatalf("NewDiffProvider: %v", err)
	}
	files := prov.Files()
	if len(files) != 3 {
		t.Fatalf("expected 3 files (1 staged, 1 unstaged, 1 untracked), got %d: %+v", len(files), files)
	}
	if files[0].Path != "staged.go" || files[0].Section != SectionStaged {
		t.Fatalf("expected staged.go in %q, got %+v", SectionStaged, files[0])
	}
	if files[1].Path != "hello.go" || files[1].Section != SectionUnstaged {
		t.Fatalf("expected hello.go in %q, got %+v", SectionUnstaged, files[1])
	}
	if files[2].Path != "newfile.txt" || files[2].Section != SectionUnstaged || files[2].Status != model.StatusUntracked {
		t.Fatalf("expected newfile.txt untracked in %q, got %+v", SectionUnstaged, files[2])
	}

	// Stage hello.go -> should move into Staged Changes.
	if err := prov.StageFile(ctx, "hello.go"); err != nil {
		t.Fatalf("StageFile(hello.go): %v", err)
	}
	foundStagedHello := false
	for _, f := range prov.Files() {
		if f.Path == "hello.go" && f.Section == SectionStaged {
			foundStagedHello = true
		}
	}
	if !foundStagedHello {
		t.Fatalf("expected hello.go to be in Staged Changes after StageFile")
	}

	// Unstage hello.go -> should move back to Changes.
	if err := prov.UnstageFile(ctx, "hello.go"); err != nil {
		t.Fatalf("UnstageFile(hello.go): %v", err)
	}
	foundUnstagedHello := false
	for _, f := range prov.Files() {
		if f.Path == "hello.go" && f.Section == SectionUnstaged {
			foundUnstagedHello = true
		}
	}
	if !foundUnstagedHello {
		t.Fatalf("expected hello.go to be back in Changes after UnstageFile")
	}

	lines, err := prov.LoadFileLines(ctx, "hello.go", model.SideRight, 1, 5)
	if err != nil || len(lines) < 4 {
		t.Fatalf("LoadFileLines failed: %v (%d lines)", err, len(lines))
	}

	showProv, err := NewShowProvider(ctx, dir, "HEAD")
	if err != nil {
		t.Fatalf("NewShowProvider: %v", err)
	}
	if len(showProv.Files()) != 1 || showProv.Files()[0].Status != model.StatusAdded {
		t.Fatalf("unexpected show files: %+v", showProv.Files())
	}
}

func TestGitProviderMergeConflictDetectionAndResolution(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	run("init")
	p := filepath.Join(dir, "app.go")
	_ = os.WriteFile(p, []byte("package main\nvar v = 1\n"), 0o644)
	run("add", "app.go")
	run("commit", "-m", "base")

	run("checkout", "-b", "feature")
	_ = os.WriteFile(p, []byte("package main\nvar v = 2\n"), 0o644)
	run("add", "app.go")
	run("commit", "-m", "feature change")

	run("checkout", "-")
	_ = os.WriteFile(p, []byte("package main\nvar v = 3\n"), 0o644)
	run("add", "app.go")
	run("commit", "-m", "main change")

	// Trigger a merge conflict (expected non-zero exit code).
	mergeCmd := exec.Command("git", "merge", "feature")
	mergeCmd.Dir = dir
	_ = mergeCmd.Run()

	ctx := context.Background()
	prov, err := NewDiffProvider(ctx, dir, nil)
	if err != nil {
		t.Fatalf("NewDiffProvider during conflict: %v", err)
	}
	files := prov.Files()
	if len(files) != 1 {
		t.Fatalf("expected 1 conflicted file, got %d: %+v", len(files), files)
	}
	if files[0].Section != SectionMerge || files[0].Status != model.StatusConflicted || files[0].ConflictCount != 1 {
		t.Fatalf("unexpected conflicted entry: %+v", files[0])
	}

	// Resolve conflict on disk and stage it -> should move to Staged Changes.
	_ = os.WriteFile(p, []byte("package main\nvar v = 2\n"), 0o644)
	if err := prov.StageFile(ctx, "app.go"); err != nil {
		t.Fatalf("StageFile after resolve: %v", err)
	}
	after := prov.Files()
	if len(after) != 1 || after[0].Section != SectionStaged || after[0].ConflictCount != 0 {
		t.Fatalf("expected app.go in Staged Changes after resolve, got %+v", after)
	}
}
