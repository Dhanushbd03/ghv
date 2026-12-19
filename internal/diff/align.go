package diff

import "github.com/dhanush/github-viewer/internal/model"

// HighlightSpan marks a byte range [Start, End) in a line for intra-line word diff highlighting.
type HighlightSpan struct {
	Start int
	End   int
}

// AlignedRow represents a single visual row in Side-by-Side (Split) diff mode.
type AlignedRow struct {
	Left       model.DiffLine
	Right      model.DiffLine
	LeftSpans  []HighlightSpan
	RightSpans []HighlightSpan
}

// AlignHunk aligns a diff hunk into side-by-side rows matching VS Code's split diff layout.
// Contiguous delete/add blocks are paired row-by-row with intra-line word diff highlights;
// excess lines on either side get a LineFiller (diagonal-hatch) counterpart on the opposite side.
func AlignHunk(hunk model.DiffHunk, ignoreWhitespace bool) []AlignedRow {
	var rows []AlignedRow
	lines := hunk.Lines
	i := 0
	for i < len(lines) {
		if lines[i].Kind == model.LineContext {
			rows = append(rows, AlignedRow{
				Left:  lines[i],
				Right: lines[i],
			})
			i++
			continue
		}

		// Collect contiguous block of removals followed by additions.
		var removed []model.DiffLine
		for i < len(lines) && lines[i].Kind == model.LineRemoved {
			removed = append(removed, lines[i])
			i++
		}
		var added []model.DiffLine
		for i < len(lines) && lines[i].Kind == model.LineAdded {
			added = append(added, lines[i])
			i++
		}

		maxLen := len(removed)
		if len(added) > maxLen {
			maxLen = len(added)
		}

		for j := 0; j < maxLen; j++ {
			var row AlignedRow
			hasLeft := j < len(removed)
			hasRight := j < len(added)

			if hasLeft {
				row.Left = removed[j]
			} else {
				row.Left = model.DiffLine{Kind: model.LineFiller}
			}

			if hasRight {
				row.Right = added[j]
			} else {
				row.Right = model.DiffLine{Kind: model.LineFiller}
			}

			if hasLeft && hasRight {
				if ignoreWhitespace && normalizeWS(row.Left.Content) == normalizeWS(row.Right.Content) {
					row.Left.Kind = model.LineContext
					row.Right.Kind = model.LineContext
				} else {
					row.LeftSpans, row.RightSpans = ComputeIntraLineSpans(row.Left.Content, row.Right.Content)
				}
			}

			rows = append(rows, row)
		}
	}
	return rows
}

func normalizeWS(s string) string {
	out := make([]byte, 0, len(s))
	inSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' {
			if !inSpace {
				out = append(out, ' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		out = append(out, c)
	}
	return string(out)
}
