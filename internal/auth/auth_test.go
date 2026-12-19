package auth

import "testing"

func TestParseRemoteURL(t *testing.T) {
	cases := []struct {
		raw   string
		host  string
		owner string
		name  string
	}{
		{"git@github.com:dhanush/github-viewer.git", "github.com", "dhanush", "github-viewer"},
		{"https://github.com/dhanush/github-viewer.git", "github.com", "dhanush", "github-viewer"},
		{"https://github.com/dhanush/github-viewer/", "github.com", "dhanush", "github-viewer"},
		{"ssh://git@github.enterprise.local/org/repo.git", "github.enterprise.local", "org", "repo"},
	}
	for _, tc := range cases {
		got, err := ParseRemoteURL(tc.raw)
		if err != nil {
			t.Fatalf("ParseRemoteURL(%q) error: %v", tc.raw, err)
		}
		if got.Host != tc.host || got.Owner != tc.owner || got.Name != tc.name {
			t.Fatalf("ParseRemoteURL(%q) = %+v, want %s/%s@%s", tc.raw, got, tc.owner, tc.name, tc.host)
		}
	}
}

func TestParsePRTarget(t *testing.T) {
	fb := RepoRef{Owner: "acme", Name: "app", Host: "github.com"}

	ref, num, err := ParsePRTarget("https://github.com/foo/bar/pull/42/files", fb)
	if err != nil || ref.Owner != "foo" || ref.Name != "bar" || num != 42 {
		t.Fatalf("URL parse failed: %+v %d %v", ref, num, err)
	}

	ref, num, err = ParsePRTarget("org/svc#99", fb)
	if err != nil || ref.Owner != "org" || ref.Name != "svc" || num != 99 {
		t.Fatalf("slug parse failed: %+v %d %v", ref, num, err)
	}

	ref, num, err = ParsePRTarget("#17", fb)
	if err != nil || ref.Owner != "acme" || ref.Name != "app" || num != 17 {
		t.Fatalf("number parse failed: %+v %d %v", ref, num, err)
	}
}
