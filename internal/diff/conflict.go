package diff

import "strings"

// ConflictChoice represents a merge conflict resolution strategy.
type ConflictChoice int

const (
	AcceptCurrent ConflictChoice = iota
	AcceptIncoming
	AcceptBoth
	AcceptBase
)

// ConflictLineRole classifies a line's position inside a merge conflict block.
type ConflictLineRole int

const (
	RoleNone ConflictLineRole = iota
	RoleCurrentHeader
	RoleCurrentBody
	RoleBaseHeader
	RoleBaseBody
	RoleSeparator
	RoleIncomingBody
	RoleIncomingHeader
)

// ConflictBlock describes a single git merge conflict region in a file (0-indexed line indices).
type ConflictBlock struct {
	StartLine     int // Line index of "<<<<<<< ..."
	BaseLine      int // Line index of "||||||| ..." (diff3), or -1 if absent
	SepLine       int // Line index of "======="
	EndLine       int // Line index of ">>>>>>> ..."
	CurrentLabel  string
	IncomingLabel string
}

// ParseConflicts scans lines and returns all well-formed git merge conflict blocks.
// Supports both standard 2-way markers (<<<<<<<, =======, >>>>>>>) and
// diff3 3-way markers (<<<<<<<, |||||||, =======, >>>>>>>).
func ParseConflicts(lines []string) []ConflictBlock {
	var blocks []ConflictBlock
	i := 0
	for i < len(lines) {
		if !strings.HasPrefix(lines[i], "<<<<<<<") {
			i++
			continue
		}
		start := i
		curLabel := strings.TrimSpace(strings.TrimPrefix(lines[i], "<<<<<<<"))
		baseLine := -1
		sepLine := -1
		endLine := -1

		for j := i + 1; j < len(lines); j++ {
			ln := lines[j]
			if strings.HasPrefix(ln, "<<<<<<<") {
				// Nested or unclosed conflict; restart scan from here.
				i = j - 1
				break
			}
			if sepLine == -1 && baseLine == -1 && strings.HasPrefix(ln, "|||||||") {
				baseLine = j
				continue
			}
			if sepLine == -1 && strings.HasPrefix(ln, "=======") {
				sepLine = j
				continue
			}
			if sepLine != -1 && strings.HasPrefix(ln, ">>>>>>>") {
				endLine = j
				incLabel := strings.TrimSpace(strings.TrimPrefix(ln, ">>>>>>>"))
				blocks = append(blocks, ConflictBlock{
					StartLine:     start,
					BaseLine:      baseLine,
					SepLine:       sepLine,
					EndLine:       endLine,
					CurrentLabel:  curLabel,
					IncomingLabel: incLabel,
				})
				i = j
				break
			}
		}
		i++
	}
	return blocks
}

// HasConflicts reports whether lines contain at least one merge conflict block.
func HasConflicts(lines []string) bool {
	return len(ParseConflicts(lines)) > 0
}

// CountConflicts returns the number of merge conflict blocks in raw file text.
func CountConflicts(content string) int {
	if !strings.Contains(content, "<<<<<<<") {
		return 0
	}
	raw := strings.ReplaceAll(content, "\r\n", "\n")
	return len(ParseConflicts(strings.Split(raw, "\n")))
}

// ResolveConflict returns a new slice of lines with block replaced according to choice.
func ResolveConflict(lines []string, block ConflictBlock, choice ConflictChoice) []string {
	if block.StartLine < 0 || block.EndLine >= len(lines) || block.StartLine >= block.EndLine || block.SepLine <= block.StartLine || block.SepLine >= block.EndLine {
		out := make([]string, len(lines))
		copy(out, lines)
		return out
	}

	curEnd := block.SepLine
	if block.BaseLine > block.StartLine && block.BaseLine < block.SepLine {
		curEnd = block.BaseLine
	}
	currentLines := lines[block.StartLine+1 : curEnd]
	incomingLines := lines[block.SepLine+1 : block.EndLine]

	var replacement []string
	switch choice {
	case AcceptCurrent:
		replacement = currentLines
	case AcceptIncoming:
		replacement = incomingLines
	case AcceptBoth:
		replacement = make([]string, 0, len(currentLines)+len(incomingLines))
		replacement = append(replacement, currentLines...)
		replacement = append(replacement, incomingLines...)
	case AcceptBase:
		if block.BaseLine > block.StartLine && block.BaseLine < block.SepLine {
			replacement = lines[block.BaseLine+1 : block.SepLine]
		} else {
			replacement = currentLines
		}
	default:
		replacement = currentLines
	}

	out := make([]string, 0, len(lines)-(block.EndLine-block.StartLine+1)+len(replacement))
	out = append(out, lines[:block.StartLine]...)
	out = append(out, replacement...)
	out = append(out, lines[block.EndLine+1:]...)
	return out
}

// ResolveAllConflicts resolves every conflict block in lines using choice.
// Returns the updated lines and the number of conflicts resolved.
func ResolveAllConflicts(lines []string, choice ConflictChoice) ([]string, int) {
	blocks := ParseConflicts(lines)
	if len(blocks) == 0 {
		out := make([]string, len(lines))
		copy(out, lines)
		return out, 0
	}
	out := make([]string, len(lines))
	copy(out, lines)
	// Resolve from bottom to top so earlier line indices remain valid.
	for i := len(blocks) - 1; i >= 0; i-- {
		out = ResolveConflict(out, blocks[i], choice)
	}
	return out, len(blocks)
}

// ClassifyConflictLine returns the ConflictLineRole and enclosing ConflictBlock index (or -1) for lineIdx.
func ClassifyConflictLine(blocks []ConflictBlock, lineIdx int) (ConflictLineRole, int) {
	for i, b := range blocks {
		if lineIdx < b.StartLine || lineIdx > b.EndLine {
			continue
		}
		switch {
		case lineIdx == b.StartLine:
			return RoleCurrentHeader, i
		case b.BaseLine != -1 && lineIdx == b.BaseLine:
			return RoleBaseHeader, i
		case b.BaseLine != -1 && lineIdx > b.BaseLine && lineIdx < b.SepLine:
			return RoleBaseBody, i
		case lineIdx < b.SepLine:
			return RoleCurrentBody, i
		case lineIdx == b.SepLine:
			return RoleSeparator, i
		case lineIdx < b.EndLine:
			return RoleIncomingBody, i
		case lineIdx == b.EndLine:
			return RoleIncomingHeader, i
		}
	}
	return RoleNone, -1
}
