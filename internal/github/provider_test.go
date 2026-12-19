package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dhanush/github-viewer/internal/auth"
	"github.com/dhanush/github-viewer/internal/model"
)

func TestLoadPRAndMutations(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graphql" {
			var req gqlRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch {
			case strings.Contains(req.Query, "pullRequest(number:"):
				_, _ = w.Write([]byte(`{
					"data": {
						"repository": {
							"pullRequest": {
								"id": "PR_1",
								"number": 42,
								"title": "Fix race",
								"body": "## Summary\nFixes lock",
								"state": "OPEN",
								"isDraft": false,
								"headRefName": "fix-race",
								"headRefOid": "abc123",
								"baseRefName": "main",
								"baseRefOid": "def456",
								"additions": 2,
								"deletions": 1,
								"changedFiles": 1,
								"author": {"login": "dhanush"},
								"files": {"nodes": [{"path": "token.go", "additions": 2, "deletions": 1, "changeType": "MODIFIED", "viewerViewedState": "UNVIEWED"}]},
								"reviewThreads": {"nodes": [{
									"id": "TH_1",
									"path": "token.go",
									"line": 2,
									"diffSide": "RIGHT",
									"isResolved": false,
									"comments": {"nodes": [{"id": "C_1", "body": "Looks good?", "author": {"login": "alex"}}]}
								}]},
								"commits": {"nodes": []}
							}
						}
					}
				}`))
			case strings.Contains(req.Query, "markFileAsViewed"):
				_, _ = w.Write([]byte(`{"data":{"markFileAsViewed":{"clientMutationId":"1"}}}`))
			case strings.Contains(req.Query, "resolveReviewThread"):
				_, _ = w.Write([]byte(`{"data":{"resolveReviewThread":{"thread":{"isResolved":true}}}}`))
			default:
				_, _ = w.Write([]byte(`{"data":{}}`))
			}
			return
		}
		if strings.HasSuffix(r.URL.Path, "/pulls/42") {
			_, _ = w.Write([]byte("diff --git a/token.go b/token.go\n--- a/token.go\n+++ b/token.go\n@@ -1,2 +1,3 @@\n func A() {\n- old()\n+ new()\n+ ok()\n }\n"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewClient(auth.Credentials{Token: "test", Host: "github.com", APIBase: srv.URL})
	prov, err := LoadPR(context.Background(), client, "acme", "repo", 42)
	if err != nil {
		t.Fatalf("LoadPR failed: %v", err)
	}
	if prov.Title() != "#42 Fix race" {
		t.Fatalf("unexpected title: %s", prov.Title())
	}
	if len(prov.Files()) != 1 || prov.Files()[0].CommentCount != 1 {
		t.Fatalf("unexpected files: %+v", prov.Files())
	}
	if err := prov.ToggleViewed(context.Background(), "token.go", true); err != nil {
		t.Fatalf("ToggleViewed failed: %v", err)
	}
	if !prov.Files()[0].Viewed {
		t.Fatalf("expected file to be marked viewed")
	}
	if err := prov.ResolveThread(context.Background(), "TH_1", true); err != nil {
		t.Fatalf("ResolveThread failed: %v", err)
	}
	if !prov.ThreadsForFile("token.go")[0].IsResolved {
		t.Fatalf("expected thread TH_1 to be resolved")
	}
	if prov.Metadata().State != "OPEN" || prov.Files()[0].Status != model.StatusModified {
		t.Fatalf("unexpected metadata/status")
	}
}
