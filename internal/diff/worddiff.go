package diff

import (
	"github.com/sergi/go-diff/diffmatchpatch"
)

// ComputeIntraLineSpans computes exact changed character byte spans on the old (left) and new (right)
// strings so the diff editor can highlight modified words/tokens with stronger VS Code backgrounds.
func ComputeIntraLineSpans(oldText, newText string) (leftSpans []HighlightSpan, rightSpans []HighlightSpan) {
	if oldText == newText || oldText == "" || newText == "" {
		return nil, nil
	}
	// Skip expensive intra-line diff on extremely long minified lines.
	if len(oldText) > 2000 || len(newText) > 2000 {
		return nil, nil
	}

	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(oldText, newText, false)
	diffs = dmp.DiffCleanupSemantic(diffs)

	leftPos := 0
	rightPos := 0
	for _, d := range diffs {
		n := len(d.Text)
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			leftPos += n
			rightPos += n
		case diffmatchpatch.DiffDelete:
			if n > 0 {
				leftSpans = append(leftSpans, HighlightSpan{Start: leftPos, End: leftPos + n})
			}
			leftPos += n
		case diffmatchpatch.DiffInsert:
			if n > 0 {
				rightSpans = append(rightSpans, HighlightSpan{Start: rightPos, End: rightPos + n})
			}
			rightPos += n
		}
	}

	return leftSpans, rightSpans
}
