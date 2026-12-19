package diff

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/dhanush/github-viewer/internal/model"
)

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$`)

// ParseUnifiedDiff parses a full multi-file unified git diff into FileDiff structs.
func ParseUnifiedDiff(raw string) []model.FileDiff {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var files []model.FileDiff
	var cur *model.FileDiff
	var curHunk *model.DiffHunk
	oldNum, newNum := 0, 0

	flushHunk := func() {
		if cur != nil && curHunk != nil {
			cur.Hunks = append(cur.Hunks, *curHunk)
			curHunk = nil
		}
	}
	flushFile := func() {
		flushHunk()
		if cur != nil {
			files = append(files, *cur)
			cur = nil
		}
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flushFile()
			oldPath, newPath := parseDiffGitHeader(line)
			cur = &model.FileDiff{
				Path:    newPath,
				OldPath: oldPath,
				Status:  model.StatusModified,
			}
			if oldPath == newPath {
				cur.OldPath = ""
			}

		case cur != nil && strings.HasPrefix(line, "new file mode"):
			cur.Status = model.StatusAdded

		case cur != nil && strings.HasPrefix(line, "deleted file mode"):
			cur.Status = model.StatusDeleted

		case cur != nil && strings.HasPrefix(line, "rename from "):
			cur.Status = model.StatusRenamed
			cur.OldPath = strings.TrimPrefix(line, "rename from ")

		case cur != nil && strings.HasPrefix(line, "rename to "):
			cur.Status = model.StatusRenamed
			cur.Path = strings.TrimPrefix(line, "rename to ")

		case cur != nil && (strings.HasPrefix(line, "Binary files ") || line == "GIT binary patch"):
			cur.IsBinary = true

		case cur != nil && strings.HasPrefix(line, "--- "):
			p := cleanDiffPath(strings.TrimPrefix(line, "--- "))
			if p == "/dev/null" {
				cur.Status = model.StatusAdded
			} else if cur.Path == "" {
				cur.Path = p
			}

		case cur != nil && strings.HasPrefix(line, "+++ "):
			p := cleanDiffPath(strings.TrimPrefix(line, "+++ "))
			if p == "/dev/null" {
				cur.Status = model.StatusDeleted
			} else {
				cur.Path = p
			}

		case strings.HasPrefix(line, "@@ "):
			if cur == nil {
				// Single-file patch without diff --git header (common from GitHub API patch field).
				cur = &model.FileDiff{Status: model.StatusModified}
			}
			flushHunk()
			m := hunkHeaderRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			oStart, _ := strconv.Atoi(m[1])
			oCount := 1
			if m[2] != "" {
				oCount, _ = strconv.Atoi(m[2])
			}
			nStart, _ := strconv.Atoi(m[3])
			nCount := 1
			if m[4] != "" {
				nCount, _ = strconv.Atoi(m[4])
			}
			oldNum = oStart
			newNum = nStart
			curHunk = &model.DiffHunk{
				Header:   line,
				OldStart: oStart,
				OldCount: oCount,
				NewStart: nStart,
				NewCount: nCount,
			}

		case curHunk != nil:
			if line == `\ No newline at end of file` {
				continue
			}
			if line == "" {
				// Trailing empty line at EOF of raw string; only treat as context if within expected hunk counts.
				continue
			}
			switch line[0] {
			case '+':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind:    model.LineAdded,
					NewNum:  newNum,
					Content: line[1:],
				})
				newNum++
				cur.Additions++
			case '-':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind:    model.LineRemoved,
					OldNum:  oldNum,
					Content: line[1:],
				})
				oldNum++
				cur.Deletions++
			case ' ':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind:    model.LineContext,
					OldNum:  oldNum,
					NewNum:  newNum,
					Content: line[1:],
				})
				oldNum++
				newNum++
			}
		}
	}

	flushFile()
	return files
}

// ParseSingleFilePatch parses a single file's patch (with or without diff --git header).
func ParseSingleFilePatch(path string, status model.FileStatus, raw string) model.FileDiff {
	parsed := ParseUnifiedDiff(raw)
	if len(parsed) == 0 {
		return model.FileDiff{
			Path:   path,
			Status: status,
		}
	}
	fd := parsed[0]
	if fd.Path == "" {
		fd.Path = path
	}
	if status != "" && fd.Status == model.StatusModified {
		fd.Status = status
	}
	return fd
}

// SplitMultiFilePatches splits a full unified diff string into a map[path]rawPatch.
func SplitMultiFilePatches(raw string) map[string]string {
	result := make(map[string]string)
	if strings.TrimSpace(raw) == "" {
		return result
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var curPath string
	var buf strings.Builder

	flush := func() {
		if curPath != "" && buf.Len() > 0 {
			result[curPath] = buf.String()
		}
		buf.Reset()
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			_, newPath := parseDiffGitHeader(line)
			curPath = newPath
		} else if strings.HasPrefix(line, "rename to ") {
			curPath = strings.TrimPrefix(line, "rename to ")
		} else if strings.HasPrefix(line, "+++ ") {
			p := cleanDiffPath(strings.TrimPrefix(line, "+++ "))
			if p != "/dev/null" && p != "" {
				curPath = p
			}
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	flush()
	return result
}

func parseDiffGitHeader(line string) (oldPath, newPath string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	// Handle quoted paths or standard "a/path b/path".
	idx := strings.Index(rest, " b/")
	if idx > 0 {
		oldPath = strings.TrimPrefix(rest[:idx], "a/")
		newPath = strings.TrimPrefix(rest[idx+1:], "b/")
		return strings.Trim(oldPath, `"`), strings.Trim(newPath, `"`)
	}
	parts := strings.Fields(rest)
	if len(parts) >= 2 {
		return cleanDiffPath(parts[0]), cleanDiffPath(parts[1])
	}
	return "", ""
}

func cleanDiffPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"`)
	if p == "/dev/null" {
		return p
	}
	if strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/") {
		return p[2:]
	}
	return p
}
