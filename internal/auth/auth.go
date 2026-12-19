package auth

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// Credentials holds the resolved GitHub token and API base URL.
type Credentials struct {
	Token   string
	Host    string // e.g. "github.com"
	APIBase string // e.g. "https://api.github.com"
}

// Resolve finds GitHub credentials via GH_TOKEN / GITHUB_TOKEN or `gh auth token`.
func Resolve() (Credentials, error) {
	host := strings.TrimSpace(os.Getenv("GH_HOST"))
	if host == "" {
		host = "github.com"
	}
	apiBase := "https://api.github.com"
	if host != "github.com" {
		apiBase = fmt.Sprintf("https://%s/api/v3", host)
	}

	if tok := strings.TrimSpace(os.Getenv("GH_TOKEN")); tok != "" {
		return Credentials{Token: tok, Host: host, APIBase: apiBase}, nil
	}
	if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
		return Credentials{Token: tok, Host: host, APIBase: apiBase}, nil
	}

	args := []string{"auth", "token"}
	if host != "github.com" {
		args = append(args, "--hostname", host)
	}
	cmd := exec.Command("gh", args...)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Credentials{}, errors.New("GitHub authentication not found. Run 'gh auth login' or set GITHUB_TOKEN")
	}
	tok := strings.TrimSpace(out.String())
	if tok == "" {
		return Credentials{}, errors.New("empty token returned by 'gh auth token'; run 'gh auth login'")
	}
	return Credentials{Token: tok, Host: host, APIBase: apiBase}, nil
}

// RepoRef identifies a GitHub repository.
type RepoRef struct {
	Owner string
	Name  string
	Host  string
}

func (r RepoRef) String() string {
	return r.Owner + "/" + r.Name
}

var (
	sshRemoteRe   = regexp.MustCompile(`^git@([^:]+):([^/]+)/([^/]+?)(?:\.git)?$`)
	httpsRemoteRe = regexp.MustCompile(`^https?://(?:[^@]+@)?([^/]+)/([^/]+)/([^/]+?)(?:\.git)?/?$`)
	sshURLRe      = regexp.MustCompile(`^ssh://git@([^/]+)/([^/]+)/([^/]+?)(?:\.git)?/?$`)
)

// ParseRemoteURL extracts owner/repo/host from a git remote URL.
func ParseRemoteURL(raw string) (RepoRef, error) {
	raw = strings.TrimSpace(raw)
	for _, re := range []*regexp.Regexp{sshRemoteRe, httpsRemoteRe, sshURLRe} {
		if m := re.FindStringSubmatch(raw); m != nil {
			return RepoRef{Host: m[1], Owner: m[2], Name: m[3]}, nil
		}
	}
	return RepoRef{}, fmt.Errorf("cannot parse GitHub remote URL: %q", raw)
}

// DetectRepoFromCwd inspects `git remote get-url origin` in dir (or cwd if empty).
func DetectRepoFromCwd(dir string) (RepoRef, error) {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.Output()
	if err != nil {
		return RepoRef{}, fmt.Errorf("not a git repository with an origin remote: %w", err)
	}
	return ParseRemoteURL(string(out))
}

var prURLRe = regexp.MustCompile(`https?://[^/]+/([^/]+)/([^/]+)/pull/(\d+)`)
var prSlugRe = regexp.MustCompile(`^([^/]+)/([^#]+)#(\d+)$`)

// ParsePRTarget parses a PR argument: "123", "#123", "owner/repo#123", or full GitHub PR URL.
func ParsePRTarget(arg string, fallback RepoRef) (RepoRef, int, error) {
	arg = strings.TrimSpace(arg)
	if m := prURLRe.FindStringSubmatch(arg); m != nil {
		var num int
		_, _ = fmt.Sscanf(m[3], "%d", &num)
		return RepoRef{Owner: m[1], Name: m[2], Host: fallback.Host}, num, nil
	}
	if m := prSlugRe.FindStringSubmatch(arg); m != nil {
		var num int
		_, _ = fmt.Sscanf(m[3], "%d", &num)
		return RepoRef{Owner: m[1], Name: m[2], Host: fallback.Host}, num, nil
	}
	cleaned := strings.TrimPrefix(arg, "#")
	var num int
	if _, err := fmt.Sscanf(cleaned, "%d", &num); err == nil && num > 0 {
		if fallback.Owner == "" || fallback.Name == "" {
			return RepoRef{}, 0, errors.New("repository not detected; pass owner/repo#number or full PR URL")
		}
		return fallback, num, nil
	}
	return RepoRef{}, 0, fmt.Errorf("invalid PR target %q (expected number, owner/repo#number, or URL)", arg)
}
