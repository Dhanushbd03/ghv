package diff

import (
	"reflect"
	"testing"
)

func TestParseAndResolveStandardConflict(t *testing.T) {
	lines := []string{
		"package main",
		"<<<<<<< HEAD",
		"const msg = \"ours\"",
		"=======",
		"const msg = \"theirs\"",
		">>>>>>> feature",
		"func main() {}",
	}

	blocks := ParseConflicts(lines)
	if len(blocks) != 1 {
		t.Fatalf("expected 1 conflict block, got %d", len(blocks))
	}
	b := blocks[0]
	if b.StartLine != 1 || b.BaseLine != -1 || b.SepLine != 3 || b.EndLine != 5 {
		t.Fatalf("unexpected block bounds: %+v", b)
	}
	if b.CurrentLabel != "HEAD" || b.IncomingLabel != "feature" {
		t.Fatalf("unexpected labels: %q / %q", b.CurrentLabel, b.IncomingLabel)
	}

	cur := ResolveConflict(lines, b, AcceptCurrent)
	wantCur := []string{"package main", "const msg = \"ours\"", "func main() {}"}
	if !reflect.DeepEqual(cur, wantCur) {
		t.Fatalf("AcceptCurrent = %#v, want %#v", cur, wantCur)
	}

	inc := ResolveConflict(lines, b, AcceptIncoming)
	wantInc := []string{"package main", "const msg = \"theirs\"", "func main() {}"}
	if !reflect.DeepEqual(inc, wantInc) {
		t.Fatalf("AcceptIncoming = %#v, want %#v", inc, wantInc)
	}

	both := ResolveConflict(lines, b, AcceptBoth)
	wantBoth := []string{"package main", "const msg = \"ours\"", "const msg = \"theirs\"", "func main() {}"}
	if !reflect.DeepEqual(both, wantBoth) {
		t.Fatalf("AcceptBoth = %#v, want %#v", both, wantBoth)
	}
}

func TestParseAndResolveDiff3Conflict(t *testing.T) {
	lines := []string{
		"<<<<<<< HEAD",
		"ours",
		"||||||| merged common ancestors",
		"base",
		"=======",
		"theirs",
		">>>>>>> branch",
	}

	blocks := ParseConflicts(lines)
	if len(blocks) != 1 {
		t.Fatalf("expected 1 diff3 conflict block, got %d", len(blocks))
	}
	b := blocks[0]
	if b.BaseLine != 2 || b.SepLine != 4 || b.EndLine != 6 {
		t.Fatalf("unexpected diff3 bounds: %+v", b)
	}

	if got := ResolveConflict(lines, b, AcceptCurrent); !reflect.DeepEqual(got, []string{"ours"}) {
		t.Fatalf("diff3 AcceptCurrent = %#v", got)
	}
	if got := ResolveConflict(lines, b, AcceptBase); !reflect.DeepEqual(got, []string{"base"}) {
		t.Fatalf("diff3 AcceptBase = %#v", got)
	}
	if got := ResolveConflict(lines, b, AcceptIncoming); !reflect.DeepEqual(got, []string{"theirs"}) {
		t.Fatalf("diff3 AcceptIncoming = %#v", got)
	}
	if got := ResolveConflict(lines, b, AcceptBoth); !reflect.DeepEqual(got, []string{"ours", "theirs"}) {
		t.Fatalf("diff3 AcceptBoth = %#v", got)
	}
}

func TestResolveAllConflictsAndClassify(t *testing.T) {
	lines := []string{
		"top",
		"<<<<<<< HEAD",
		"a1",
		"=======",
		"b1",
		">>>>>>> feat",
		"mid",
		"<<<<<<< HEAD",
		"a2",
		"=======",
		"b2",
		">>>>>>> feat",
		"bot",
	}

	blocks := ParseConflicts(lines)
	if len(blocks) != 2 {
		t.Fatalf("expected 2 conflicts, got %d", len(blocks))
	}
	if role, idx := ClassifyConflictLine(blocks, 1); role != RoleCurrentHeader || idx != 0 {
		t.Fatalf("line 1 role=%v idx=%d", role, idx)
	}
	if role, idx := ClassifyConflictLine(blocks, 8); role != RoleCurrentBody || idx != 1 {
		t.Fatalf("line 8 role=%v idx=%d", role, idx)
	}
	if role, idx := ClassifyConflictLine(blocks, 9); role != RoleSeparator || idx != 1 {
		t.Fatalf("line 9 role=%v idx=%d", role, idx)
	}

	resolved, n := ResolveAllConflicts(lines, AcceptIncoming)
	if n != 2 {
		t.Fatalf("expected 2 resolved, got %d", n)
	}
	want := []string{"top", "b1", "mid", "b2", "bot"}
	if !reflect.DeepEqual(resolved, want) {
		t.Fatalf("ResolveAllConflicts = %#v, want %#v", resolved, want)
	}
	if HasConflicts(resolved) {
		t.Fatalf("expected no remaining conflicts")
	}
}
