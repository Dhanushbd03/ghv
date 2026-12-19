package diff

import (
	"fmt"

	"github.com/dhanush/github-viewer/internal/model"
)

// VirtualRowKind discriminates the type of row in the virtualized diff viewport.
type VirtualRowKind int

const (
	RowUnchangedBar VirtualRowKind = iota // "⇕ N unchanged lines  [▲ +20] [▼ +20] [All]"
	RowCode                               // Split or Unified code line
	RowThreadHeader                       // Inline review thread top border + author
	RowThreadBody                         // Inline review thread body line
	RowThreadFooter                       // Inline review thread action buttons [Reply] [Resolve] [Collapse]
)

// VirtualRow is a single scrollable row inside the diff editor viewport.
type VirtualRow struct {
	Kind VirtualRowKind

	// For RowCode:
	Split      AlignedRow     // Used in Split mode
	Unified    model.DiffLine // Used in Unified mode
	HunkIndex  int
	IsChange   bool // True for added/removed lines (used for F7 hunk jumping)

	// For RowUnchangedBar:
	GapStartOld int
	GapEndOld   int
	GapStartNew int
	GapEndNew   int
	HiddenLines int
	HunkHeader  string

	// For RowThread*:
	ThreadID   string
	ThreadLine int
	ThreadSide model.DiffSide
	Thread     *model.ReviewThread
	BodyLine   string
	IsResolved bool
	IsPending  bool
}

// VirtualDocument is the pre-indexed flat row sequence for a single file diff.
type VirtualDocument struct {
	Path            string
	SplitMode       bool
	Rows            []VirtualRow
	ChangeRowIdx    []int // Row indices of the start of each change block (for F7 / Shift+F7)
	TotalAdditions  int
	TotalDeletions  int
	TotalThreadRows int
}

// BuildVirtualDocument compiles a parsed FileDiff and its inline ReviewThreads into a flat VirtualDocument.
func BuildVirtualDocument(
	fd model.FileDiff,
	threads []model.ReviewThread,
	splitMode bool,
	ignoreWhitespace bool,
	collapsedThreads map[string]bool,
	expandedLines map[int][]model.DiffLine, // hunkIdx -> extra context lines prepended above hunk
) *VirtualDocument {
	doc := &VirtualDocument{
		Path:           fd.Path,
		SplitMode:      splitMode,
		TotalAdditions: fd.Additions,
		TotalDeletions: fd.Deletions,
	}

	// Index threads by (side, line).
	type threadKey struct {
		side model.DiffSide
		line int
	}
	threadsByPos := make(map[threadKey][]model.ReviewThread)
	for _, th := range threads {
		side := th.Side
		if side == "" {
			side = model.SideRight
		}
		k := threadKey{side: side, line: th.Line}
		threadsByPos[k] = append(threadsByPos[k], th)
	}

	appendThreads := func(side model.DiffSide, lineNum int) {
		if lineNum <= 0 {
			return
		}
		list := threadsByPos[threadKey{side: side, line: lineNum}]
		for idx := range list {
			th := list[idx]
			thCopy := th
			collapsed := collapsedThreads[th.ID] || th.IsResolved
			doc.Rows = append(doc.Rows, VirtualRow{
				Kind:       RowThreadHeader,
				ThreadID:   th.ID,
				ThreadLine: th.Line,
				ThreadSide: side,
				Thread:     &thCopy,
				IsResolved: th.IsResolved,
				IsPending:  th.IsPending,
			})
			doc.TotalThreadRows++
			if !collapsed {
				for _, c := range th.Comments {
					doc.Rows = append(doc.Rows, VirtualRow{
						Kind:       RowThreadBody,
						ThreadID:   th.ID,
						ThreadLine: th.Line,
						ThreadSide: side,
						Thread:     &thCopy,
						BodyLine:   fmt.Sprintf("@%s: %s", c.Author, c.Body),
						IsResolved: th.IsResolved,
						IsPending:  c.IsPending || th.IsPending,
					})
					doc.TotalThreadRows++
				}
				doc.Rows = append(doc.Rows, VirtualRow{
					Kind:       RowThreadFooter,
					ThreadID:   th.ID,
					ThreadLine: th.Line,
					ThreadSide: side,
					Thread:     &thCopy,
					IsResolved: th.IsResolved,
					IsPending:  th.IsPending,
				})
				doc.TotalThreadRows++
			}
		}
	}

	prevOldEnd := 0
	prevNewEnd := 0

	for hIdx, hunk := range fd.Hunks {
		// Unchanged region bar between previous hunk and this hunk (or top of file).
		hidden := hunk.NewStart - prevNewEnd - 1
		if hIdx == 0 && hunk.NewStart > 1 {
			hidden = hunk.NewStart - 1
		}
		if hidden > 0 || hIdx > 0 {
			if hidden < 0 {
				hidden = 0
			}
			doc.Rows = append(doc.Rows, VirtualRow{
				Kind:        RowUnchangedBar,
				HunkIndex:   hIdx,
				GapStartOld: prevOldEnd + 1,
				GapEndOld:   hunk.OldStart - 1,
				GapStartNew: prevNewEnd + 1,
				GapEndNew:   hunk.NewStart - 1,
				HiddenLines: hidden,
				HunkHeader:  hunk.Header,
			})
		}

		// Any user-expanded context lines above this hunk.
		if extra, ok := expandedLines[hIdx]; ok {
			for _, ln := range extra {
				doc.Rows = append(doc.Rows, VirtualRow{
					Kind:      RowCode,
					Split:     AlignedRow{Left: ln, Right: ln},
					Unified:   ln,
					HunkIndex: hIdx,
				})
			}
		}

		inChange := false
		if splitMode {
			aligned := AlignHunk(hunk, ignoreWhitespace)
			for _, row := range aligned {
				isChange := row.Left.Kind != model.LineContext || row.Right.Kind != model.LineContext
				if isChange && !inChange {
					doc.ChangeRowIdx = append(doc.ChangeRowIdx, len(doc.Rows))
					inChange = true
				} else if !isChange {
					inChange = false
				}
				doc.Rows = append(doc.Rows, VirtualRow{
					Kind:      RowCode,
					Split:     row,
					HunkIndex: hIdx,
					IsChange:  isChange,
				})
				if row.Left.OldNum > 0 && row.Left.Kind == model.LineRemoved {
					appendThreads(model.SideLeft, row.Left.OldNum)
				}
				if row.Right.NewNum > 0 {
					appendThreads(model.SideRight, row.Right.NewNum)
				}
			}
		} else {
			for _, ln := range hunk.Lines {
				isChange := ln.Kind == model.LineAdded || ln.Kind == model.LineRemoved
				if isChange && !inChange {
					doc.ChangeRowIdx = append(doc.ChangeRowIdx, len(doc.Rows))
					inChange = true
				} else if !isChange {
					inChange = false
				}
				doc.Rows = append(doc.Rows, VirtualRow{
					Kind:      RowCode,
					Unified:   ln,
					HunkIndex: hIdx,
					IsChange:  isChange,
				})
				if ln.Kind == model.LineRemoved && ln.OldNum > 0 {
					appendThreads(model.SideLeft, ln.OldNum)
				} else if ln.NewNum > 0 {
					appendThreads(model.SideRight, ln.NewNum)
				}
			}
		}

		prevOldEnd = hunk.OldStart + hunk.OldCount - 1
		prevNewEnd = hunk.NewStart + hunk.NewCount - 1
	}

	return doc
}

// NextChangeRow returns the next change block row index strictly after curRow (wrapping around).
func (d *VirtualDocument) NextChangeRow(curRow int) int {
	if len(d.ChangeRowIdx) == 0 {
		return curRow
	}
	for _, idx := range d.ChangeRowIdx {
		if idx > curRow {
			return idx
		}
	}
	return d.ChangeRowIdx[0]
}

// PrevChangeRow returns the previous change block row index strictly before curRow (wrapping around).
func (d *VirtualDocument) PrevChangeRow(curRow int) int {
	if len(d.ChangeRowIdx) == 0 {
		return curRow
	}
	for i := len(d.ChangeRowIdx) - 1; i >= 0; i-- {
		if d.ChangeRowIdx[i] < curRow {
			return d.ChangeRowIdx[i]
		}
	}
	return d.ChangeRowIdx[len(d.ChangeRowIdx)-1]
}
