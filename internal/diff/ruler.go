package diff

import "github.com/dhanush/github-viewer/internal/model"

// RulerMark classifies the highest-priority diff annotation in an Overview Ruler bucket.
type RulerMark int

const (
	RulerNone RulerMark = iota
	RulerAdded
	RulerRemoved
	RulerModified // Both added and removed in this bucket
	RulerComment
)

// OverviewRuler maps a VirtualDocument's rows into `height` terminal scrollbar cells.
type OverviewRuler struct {
	Height     int
	Marks      []RulerMark
	ThumbStart int
	ThumbEnd   int
}

// ComputeOverviewRuler builds the VS Code-style scrollbar overview ruler with change & comment markers.
func ComputeOverviewRuler(doc *VirtualDocument, scrollY, viewportHeight, rulerHeight int) OverviewRuler {
	if rulerHeight <= 0 {
		return OverviewRuler{}
	}
	marks := make([]RulerMark, rulerHeight)
	total := 0
	if doc != nil {
		total = len(doc.Rows)
	}
	if total == 0 {
		return OverviewRuler{Height: rulerHeight, Marks: marks, ThumbStart: 0, ThumbEnd: rulerHeight - 1}
	}

	for i, row := range doc.Rows {
		bucket := (i * rulerHeight) / total
		if bucket >= rulerHeight {
			bucket = rulerHeight - 1
		}
		var m RulerMark
		switch row.Kind {
		case RowThreadHeader, RowThreadBody, RowThreadFooter:
			m = RulerComment
		case RowCode:
			if doc.SplitMode {
				hasAdd := row.Split.Right.Kind == model.LineAdded
				hasDel := row.Split.Left.Kind == model.LineRemoved
				switch {
				case hasAdd && hasDel:
					m = RulerModified
				case hasAdd:
					m = RulerAdded
				case hasDel:
					m = RulerRemoved
				}
			} else {
				switch row.Unified.Kind {
				case model.LineAdded:
					m = RulerAdded
				case model.LineRemoved:
					m = RulerRemoved
				}
			}
		}
		marks[bucket] = mergeRulerMark(marks[bucket], m)
	}

	thumbStart := (scrollY * rulerHeight) / total
	thumbLen := (viewportHeight * rulerHeight) / total
	if thumbLen < 1 {
		thumbLen = 1
	}
	thumbEnd := thumbStart + thumbLen - 1
	if thumbEnd >= rulerHeight {
		thumbEnd = rulerHeight - 1
	}

	return OverviewRuler{
		Height:     rulerHeight,
		Marks:      marks,
		ThumbStart: thumbStart,
		ThumbEnd:   thumbEnd,
	}
}

// RowForRulerClick converts a clicked row on the Overview Ruler into a target scrollY.
func RowForRulerClick(clickY, rulerHeight, totalRows, viewportHeight int) int {
	if rulerHeight <= 0 || totalRows <= viewportHeight {
		return 0
	}
	target := (clickY * totalRows) / rulerHeight
	target -= viewportHeight / 2
	maxScroll := totalRows - viewportHeight
	if target < 0 {
		return 0
	}
	if target > maxScroll {
		return maxScroll
	}
	return target
}

func mergeRulerMark(cur, next RulerMark) RulerMark {
	if next == RulerNone {
		return cur
	}
	if cur == RulerComment || next == RulerComment {
		return RulerComment
	}
	if cur == RulerNone {
		return next
	}
	if cur != next {
		return RulerModified
	}
	return cur
}
