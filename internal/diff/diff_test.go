package diff

import (
	"fmt"
	"strings"
	"testing"

	"github.com/dhanush/github-viewer/internal/model"
)

const sampleUnifiedDiff = `diff --git a/internal/auth/token.go b/internal/auth/token.go
index 1234567..abcdef0 100644
--- a/internal/auth/token.go
+++ b/internal/auth/token.go
@@ -40,6 +40,8 @@ func Refresh() {
 func Refresh() {
-	t := cache.Get()
+	t := cache.Lock()
+	defer cache.Unlock()
 	return t
 }
diff --git a/README.md b/README.md
new file mode 100644
--- /dev/null
+++ b/README.md
@@ -0,0 +1,2 @@
+# ghv
+Fast terminal diff viewer
`

func TestParseUnifiedDiff(t *testing.T) {
	files := ParseUnifiedDiff(sampleUnifiedDiff)
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}

	f0 := files[0]
	if f0.Path != "internal/auth/token.go" || f0.Status != model.StatusModified {
		t.Fatalf("unexpected file 0: %+v", f0)
	}
	if f0.Additions != 2 || f0.Deletions != 1 {
		t.Fatalf("expected +2 -1, got +%d -%d", f0.Additions, f0.Deletions)
	}
	if len(f0.Hunks) != 1 || len(f0.Hunks[0].Lines) != 6 {
		t.Fatalf("unexpected hunk lines: %d", len(f0.Hunks[0].Lines))
	}

	f1 := files[1]
	if f1.Path != "README.md" || f1.Status != model.StatusAdded || f1.Additions != 2 {
		t.Fatalf("unexpected file 1: %+v", f1)
	}
}

func TestAlignHunkAndIntraLine(t *testing.T) {
	files := ParseUnifiedDiff(sampleUnifiedDiff)
	rows := AlignHunk(files[0].Hunks[0], false)

	// 1 context, 2 paired/filler (1 removed + 2 added -> 2 rows, second has LineFiller on left), 2 context = 5 rows
	if len(rows) != 5 {
		t.Fatalf("expected 5 aligned rows, got %d", len(rows))
	}
	if rows[1].Left.Kind != model.LineRemoved || rows[1].Right.Kind != model.LineAdded {
		t.Fatalf("expected row 1 to pair removed & added, got %v / %v", rows[1].Left.Kind, rows[1].Right.Kind)
	}
	if len(rows[1].LeftSpans) == 0 || len(rows[1].RightSpans) == 0 {
		t.Fatalf("expected intra-line highlight spans for Get() -> Lock()")
	}
	if rows[2].Left.Kind != model.LineFiller || rows[2].Right.Kind != model.LineAdded {
		t.Fatalf("expected row 2 left to be LineFiller, got %v", rows[2].Left.Kind)
	}
}

func TestVirtualDocumentAndRuler(t *testing.T) {
	files := ParseUnifiedDiff(sampleUnifiedDiff)
	threads := []model.ReviewThread{
		{
			ID:   "th-1",
			Path: "internal/auth/token.go",
			Side: model.SideRight,
			Line: 41,
			Comments: []model.ReviewComment{
				{ID: "c-1", Author: "alex", Body: "Use RLock here?"},
			},
		},
	}

	doc := BuildVirtualDocument(files[0], threads, true, false, nil, nil)
	if len(doc.ChangeRowIdx) != 1 {
		t.Fatalf("expected 1 change block, got %d", len(doc.ChangeRowIdx))
	}
	if doc.TotalThreadRows != 3 { // header + 1 body + footer
		t.Fatalf("expected 3 thread rows, got %d", doc.TotalThreadRows)
	}

	ruler := ComputeOverviewRuler(doc, 0, 20, 10)
	if len(ruler.Marks) != 10 {
		t.Fatalf("expected ruler height 10, got %d", len(ruler.Marks))
	}
	hasComment := false
	for _, m := range ruler.Marks {
		if m == RulerComment {
			hasComment = true
		}
	}
	if !hasComment {
		t.Fatalf("expected overview ruler to contain RulerComment mark")
	}
}

func BenchmarkRenderVisibleWindow10KLines(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("diff --git a/big.go b/big.go\n--- a/big.go\n+++ b/big.go\n@@ -1,10000 +1,10000 @@\n")
	for i := 0; i < 10000; i++ {
		if i%20 == 0 {
			sb.WriteString(fmt.Sprintf("-	val := computeOld(%d)\n+	val := computeNew(%d)\n", i, i))
		} else {
			sb.WriteString(fmt.Sprintf(" 	fmt.Println(\"line\", %d)\n", i))
		}
	}
	files := ParseUnifiedDiff(sb.String())
	doc := BuildVirtualDocument(files[0], nil, true, false, nil, nil)
	hl := NewHighlighter("monokai", 4096)

	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		// Simulate rendering a 50-row viewport window.
		start := (n * 17) % (len(doc.Rows) - 50)
		for r := start; r < start+50; r++ {
			row := doc.Rows[r]
			if row.Kind == RowCode {
				_ = hl.RenderLine("big.go", row.Split.Left.Content, 4, 0, 60, "#1e1e1e", "#6e2b30", row.Split.LeftSpans, "", nil, "#d4d4d4")
				_ = hl.RenderLine("big.go", row.Split.Right.Content, 4, 0, 60, "#1e1e1e", "#2b5e38", row.Split.RightSpans, "", nil, "#d4d4d4")
			}
		}
	}
}
