package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dhanush/github-viewer/internal/diff"
	"github.com/dhanush/github-viewer/internal/model"
)

const (
	SectionMerge    = "Merge Changes"
	SectionStaged   = "Staged Changes"
	SectionUnstaged = "Changes"
)

// Provider implements model.DiffSource and model.StageableSource backed by local `git` commands.
type Provider struct {
	dir      string
	title    string
	branch   string
	baseRef  string
	headRef  string
	diffArgs []string
	files    []model.FileEntry
	patches  map[string]string
}

// NewDiffProvider runs `git diff <args...>` in dir and constructs a local DiffSource.
// When diffArgs is empty, it mirrors VS Code Source Control by loading both Staged Changes
// and unstaged/untracked Changes in separate sections.
func NewDiffProvider(ctx context.Context, dir string, diffArgs []string) (*Provider, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	branch := CurrentBranch(dir)

	if len(diffArgs) == 0 {
		return loadWorkingTreeProvider(ctx, dir, branch)
	}

	args := append([]string{"diff", "--no-color", "--find-renames", "-U3"}, diffArgs...)
	raw, err := runGit(ctx, dir, args...)
	if err != nil {
		return nil, fmt.Errorf("git diff failed: %w", err)
	}

	section := ""
	for _, a := range diffArgs {
		if a == "--staged" || a == "--cached" {
			section = SectionStaged
			break
		}
	}

	title := "git diff " + strings.Join(diffArgs, " ")
	p := buildProvider(dir, title, branch, "HEAD", "", section, raw)
	p.diffArgs = append([]string(nil), diffArgs...)
	return p, nil
}

func loadWorkingTreeProvider(ctx context.Context, dir, branch string) (*Provider, error) {
	unmergedRaw, _ := runGit(ctx, dir, "diff", "--name-only", "--diff-filter=U")
	stagedRaw, err := runGit(ctx, dir, "diff", "--cached", "--no-color", "--find-renames", "-U3")
	if err != nil {
		return nil, fmt.Errorf("git diff --cached failed: %w", err)
	}
	unstagedRaw, err := runGit(ctx, dir, "diff", "--no-color", "--find-renames", "-U3")
	if err != nil {
		return nil, fmt.Errorf("git diff failed: %w", err)
	}
	untrackedRaw, _ := runGit(ctx, dir, "ls-files", "--others", "--exclude-standard")

	p := &Provider{
		dir:     dir,
		title:   "Source Control",
		branch:  branch,
		baseRef: "HEAD",
		patches: make(map[string]string),
	}

	unmergedSet := make(map[string]bool)
	for _, rel := range strings.Split(strings.TrimSpace(unmergedRaw), "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" || unmergedSet[rel] {
			continue
		}
		unmergedSet[rel] = true

		fullPath := filepath.Join(dir, rel)
		conflicts := 0
		if data, readErr := os.ReadFile(fullPath); readErr == nil {
			conflicts = diff.CountConflicts(string(data))
		}

		// Produce a standard unified diff against HEAD so the diff viewer can render conflicted files cleanly.
		patch, _ := runGit(ctx, dir, "diff", "--no-color", "-U3", "HEAD", "--", rel)
		var entry model.FileEntry
		if strings.TrimSpace(patch) != "" {
			fd := diff.ParseSingleFilePatch(rel, model.StatusConflicted, patch)
			entry = model.FileEntry{
				Path:          rel,
				Section:       SectionMerge,
				Status:        model.StatusConflicted,
				Additions:     fd.Additions,
				Deletions:     fd.Deletions,
				IsBinary:      fd.IsBinary,
				ConflictCount: conflicts,
				Patch:         patch,
			}
		} else {
			synthPatch, adds, isBin := buildUntrackedPatch(rel, fullPath)
			entry = model.FileEntry{
				Path:          rel,
				Section:       SectionMerge,
				Status:        model.StatusConflicted,
				Additions:     adds,
				IsBinary:      isBin,
				ConflictCount: conflicts,
				Patch:         synthPatch,
			}
		}
		p.files = append(p.files, entry)
		p.patches[entry.Key()] = entry.Patch
		if _, exists := p.patches[entry.Path]; !exists {
			p.patches[entry.Path] = entry.Patch
		}
	}

	appendSection := func(section, raw string) {
		parsed := diff.ParseUnifiedDiff(raw)
		patchMap := diff.SplitMultiFilePatches(raw)
		for _, fd := range parsed {
			if unmergedSet[fd.Path] {
				continue
			}
			entry := model.FileEntry{
				Path:      fd.Path,
				OldPath:   fd.OldPath,
				Section:   section,
				Status:    fd.Status,
				Additions: fd.Additions,
				Deletions: fd.Deletions,
				IsBinary:  fd.IsBinary,
				Patch:     patchMap[fd.Path],
			}
			p.files = append(p.files, entry)
			p.patches[entry.Key()] = entry.Patch
			if _, exists := p.patches[entry.Path]; !exists {
				p.patches[entry.Path] = entry.Patch
			}
		}
	}

	appendSection(SectionStaged, stagedRaw)
	appendSection(SectionUnstaged, unstagedRaw)

	// Add untracked files under "Changes" with StatusUntracked ("U") and synthetic diff patch.
	for _, rel := range strings.Split(strings.TrimSpace(untrackedRaw), "\n") {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		fullPath := filepath.Join(dir, rel)
		info, err := os.Stat(fullPath)
		if err != nil || info.IsDir() {
			continue
		}
		patch, adds, isBin := buildUntrackedPatch(rel, fullPath)
		entry := model.FileEntry{
			Path:      rel,
			Section:   SectionUnstaged,
			Status:    model.StatusUntracked,
			Additions: adds,
			IsBinary:  isBin,
			Patch:     patch,
		}
		p.files = append(p.files, entry)
		p.patches[entry.Key()] = patch
		if _, exists := p.patches[entry.Path]; !exists {
			p.patches[entry.Path] = patch
		}
	}

	return p, nil
}

func buildUntrackedPatch(relPath, fullPath string) (string, int, bool) {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", 0, false
	}
	// Detect binary by null byte in first 8KB.
	checkLen := len(data)
	if checkLen > 8192 {
		checkLen = 8192
	}
	if bytes.IndexByte(data[:checkLen], 0) >= 0 {
		return fmt.Sprintf("diff --git a/%s b/%s\nnew file mode 100644\nBinary files /dev/null and b/%s differ\n", relPath, relPath, relPath), 0, true
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("diff --git a/%s b/%s\nnew file mode 100644\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", relPath, relPath, relPath, len(lines)))
	for _, ln := range lines {
		sb.WriteByte('+')
		sb.WriteString(ln)
		sb.WriteByte('\n')
	}
	return sb.String(), len(lines), false
}

// NewShowProvider runs `git show <commit>` in dir and constructs a local DiffSource.
func NewShowProvider(ctx context.Context, dir string, commit string) (*Provider, error) {
	if dir == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	if commit == "" {
		commit = "HEAD"
	}
	branch := CurrentBranch(dir)
	subj, _ := runGit(ctx, dir, "show", "-s", "--format=%h %s", commit)
	raw, err := runGit(ctx, dir, "show", "--no-color", "--format=", "--find-renames", "-U3", commit)
	if err != nil {
		return nil, fmt.Errorf("git show %s failed: %w", commit, err)
	}
	title := strings.TrimSpace(subj)
	if title == "" {
		title = "Commit " + commit
	}
	return buildProvider(dir, title, branch, commit+"~1", commit, "", raw), nil
}

func buildProvider(dir, title, branch, baseRef, headRef, section, rawDiff string) *Provider {
	parsed := diff.ParseUnifiedDiff(rawDiff)
	patches := diff.SplitMultiFilePatches(rawDiff)

	p := &Provider{
		dir:     dir,
		title:   title,
		branch:  branch,
		baseRef: baseRef,
		headRef: headRef,
		patches: make(map[string]string, len(parsed)*2),
	}
	for _, fd := range parsed {
		entry := model.FileEntry{
			Path:      fd.Path,
			OldPath:   fd.OldPath,
			Section:   section,
			Status:    fd.Status,
			Additions: fd.Additions,
			Deletions: fd.Deletions,
			IsBinary:  fd.IsBinary,
			Patch:     patches[fd.Path],
		}
		p.files = append(p.files, entry)
		p.patches[entry.Key()] = entry.Patch
		p.patches[entry.Path] = entry.Patch
	}
	return p
}

func (p *Provider) Title() string        { return p.title }
func (p *Provider) Subtitle() string     { return filepath.Base(p.dir) }
func (p *Provider) IsGitHub() bool       { return false }
func (p *Provider) BranchLabel() string  { return p.branch }
func (p *Provider) Files() []model.FileEntry {
	out := make([]model.FileEntry, len(p.files))
	copy(out, p.files)
	return out
}

func (p *Provider) LoadPatch(_ context.Context, keyOrPath string) (string, error) {
	if patch, ok := p.patches[keyOrPath]; ok {
		return patch, nil
	}
	return "", nil
}

// --- StageableSource implementation ---

func (p *Provider) StageFile(ctx context.Context, path string) error {
	if _, err := runGit(ctx, p.dir, "add", "--", path); err != nil {
		return fmt.Errorf("git add %s: %w", path, err)
	}
	return p.Reload(ctx)
}

func (p *Provider) UnstageFile(ctx context.Context, path string) error {
	if _, err := runGit(ctx, p.dir, "reset", "HEAD", "--", path); err != nil {
		// Fallback for repos without an initial commit.
		if _, err2 := runGit(ctx, p.dir, "rm", "--cached", "--", path); err2 != nil {
			return fmt.Errorf("git reset %s: %w", path, err)
		}
	}
	return p.Reload(ctx)
}

func (p *Provider) StageAll(ctx context.Context) error {
	if _, err := runGit(ctx, p.dir, "add", "-A"); err != nil {
		return fmt.Errorf("git add -A: %w", err)
	}
	return p.Reload(ctx)
}

func (p *Provider) UnstageAll(ctx context.Context) error {
	if _, err := runGit(ctx, p.dir, "reset", "HEAD"); err != nil {
		return fmt.Errorf("git reset HEAD: %w", err)
	}
	return p.Reload(ctx)
}

func (p *Provider) Reload(ctx context.Context) error {
	fresh, err := NewDiffProvider(ctx, p.dir, p.diffArgs)
	if err != nil {
		return err
	}
	p.files = fresh.files
	p.patches = fresh.patches
	p.branch = fresh.branch
	return nil
}

func (p *Provider) ResolveAbsPath(relPath string) string {
	return filepath.Join(p.dir, relPath)
}

func (p *Provider) LoadFileLines(ctx context.Context, path string, side model.DiffSide, startLine, endLine int) ([]string, error) {
	if startLine < 1 {
		startLine = 1
	}
	var content string
	var err error
	if side == model.SideLeft && p.baseRef != "" {
		content, err = runGit(ctx, p.dir, "show", fmt.Sprintf("%s:%s", p.baseRef, path))
	} else if p.headRef != "" {
		content, err = runGit(ctx, p.dir, "show", fmt.Sprintf("%s:%s", p.headRef, path))
	} else {
		var b []byte
		b, err = os.ReadFile(filepath.Join(p.dir, path))
		content = string(b)
	}
	if err != nil {
		return nil, err
	}
	all := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	if startLine > len(all) {
		return nil, nil
	}
	if endLine > len(all) {
		endLine = len(all)
	}
	return all[startLine-1 : endLine], nil
}

// CurrentBranch returns the active git branch name (or short SHA if detached).
func CurrentBranch(dir string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(string(out))
	if b == "HEAD" {
		cmd2 := exec.Command("git", "rev-parse", "--short", "HEAD")
		if dir != "" {
			cmd2.Dir = dir
		}
		if o2, err := cmd2.Output(); err == nil {
			return strings.TrimSpace(string(o2))
		}
	}
	return b
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
