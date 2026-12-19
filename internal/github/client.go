package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dhanush/github-viewer/internal/auth"
	"github.com/dhanush/github-viewer/internal/model"
)

// Client is a lightweight pure-Go GitHub GraphQL + REST API client.
type Client struct {
	creds      auth.Credentials
	httpClient *http.Client
	graphqlURL string
}

// NewClient constructs a GitHub API client using resolved credentials.
func NewClient(creds auth.Credentials) *Client {
	gqlURL := strings.TrimRight(creds.APIBase, "/") + "/graphql"
	return &Client{
		creds: creds,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		graphqlURL: gqlURL,
	}
}

type gqlRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Message string `json:"message"`
}

type gqlResponse struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

// DoGraphQL executes a GraphQL query/mutation and decodes data into out.
func (c *Client) DoGraphQL(ctx context.Context, query string, vars map[string]any, out any) error {
	payload, err := json.Marshal(gqlRequest{Query: query, Variables: vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graphqlURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.creds.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ghv")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("GitHub GraphQL HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed gqlResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("decode GraphQL response: %w", err)
	}
	if len(parsed.Errors) > 0 {
		msgs := make([]string, len(parsed.Errors))
		for i, e := range parsed.Errors {
			msgs[i] = e.Message
		}
		return fmt.Errorf("GitHub GraphQL error: %s", strings.Join(msgs, "; "))
	}
	if out != nil && len(parsed.Data) > 0 {
		if err := json.Unmarshal(parsed.Data, out); err != nil {
			return fmt.Errorf("unmarshal GraphQL data: %w", err)
		}
	}
	return nil
}

// DoREST performs a GET request against the GitHub REST API with a custom Accept header.
func (c *Client) DoREST(ctx context.Context, path, accept string) ([]byte, error) {
	fullURL := strings.TrimRight(c.creds.APIBase, "/") + "/" + strings.TrimLeft(path, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.creds.Token)
	req.Header.Set("User-Agent", "ghv")
	if accept != "" {
		req.Header.Set("Accept", accept)
	} else {
		req.Header.Set("Accept", "application/vnd.github+json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GitHub REST HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// FetchPRCategories fetches PRs for a repo and organizes them into VS Code's PR Explorer sections.
func (c *Client) FetchPRCategories(ctx context.Context, owner, repo, state string) ([]model.PRCategory, error) {
	states := []string{"OPEN"}
	switch strings.ToUpper(state) {
	case "CLOSED":
		states = []string{"CLOSED", "MERGED"}
	case "ALL":
		states = []string{"OPEN", "CLOSED", "MERGED"}
	}

	const q = `
query($owner: String!, $repo: String!, $states: [PullRequestState!]) {
  viewer { login }
  repository(owner: $owner, name: $repo) {
    pullRequests(first: 50, states: $states, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes {
        number
        title
        state
        isDraft
        url
        additions
        deletions
        changedFiles
        updatedAt
        headRefName
        baseRefName
        reviewDecision
        author { login }
        assignees(first: 10) { nodes { login } }
        reviewRequests(first: 10) {
          nodes {
            requestedReviewer {
              ... on User { login }
            }
          }
        }
        labels(first: 10) { nodes { name } }
      }
    }
  }
}`
	var data struct {
		Viewer struct {
			Login string `json:"login"`
		} `json:"viewer"`
		Repository struct {
			PullRequests struct {
				Nodes []struct {
					Number         int       `json:"number"`
					Title          string    `json:"title"`
					State          string    `json:"state"`
					IsDraft        bool      `json:"isDraft"`
					URL            string    `json:"url"`
					Additions      int       `json:"additions"`
					Deletions      int       `json:"deletions"`
					ChangedFiles   int       `json:"changedFiles"`
					UpdatedAt      time.Time `json:"updatedAt"`
					HeadRefName    string    `json:"headRefName"`
					BaseRefName    string    `json:"baseRefName"`
					ReviewDecision string    `json:"reviewDecision"`
					Author         struct {
						Login string `json:"login"`
					} `json:"author"`
					Assignees struct {
						Nodes []struct {
							Login string `json:"login"`
						} `json:"nodes"`
					} `json:"assignees"`
					ReviewRequests struct {
						Nodes []struct {
							RequestedReviewer struct {
								Login string `json:"login"`
							} `json:"requestedReviewer"`
						} `json:"nodes"`
					} `json:"reviewRequests"`
					Labels struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"labels"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}

	if err := c.DoGraphQL(ctx, q, map[string]any{
		"owner":  owner,
		"repo":   repo,
		"states": states,
	}, &data); err != nil {
		return nil, err
	}

	me := strings.ToLower(data.Viewer.Login)
	var waiting, assigned, created, all []model.PRSummary

	for _, n := range data.Repository.PullRequests.Nodes {
		labels := make([]string, 0, len(n.Labels.Nodes))
		for _, l := range n.Labels.Nodes {
			labels = append(labels, l.Name)
		}
		pr := model.PRSummary{
			Number:         n.Number,
			Title:          n.Title,
			Author:         n.Author.Login,
			State:          n.State,
			IsDraft:        n.IsDraft,
			HeadRef:        n.HeadRefName,
			BaseRef:        n.BaseRefName,
			ReviewDecision: n.ReviewDecision,
			Labels:         labels,
			Additions:      n.Additions,
			Deletions:      n.Deletions,
			ChangedFiles:   n.ChangedFiles,
			UpdatedAt:      n.UpdatedAt,
			URL:            n.URL,
		}
		all = append(all, pr)

		if me != "" && strings.ToLower(n.Author.Login) == me {
			created = append(created, pr)
		}
		for _, a := range n.Assignees.Nodes {
			if me != "" && strings.ToLower(a.Login) == me {
				assigned = append(assigned, pr)
				break
			}
		}
		for _, rr := range n.ReviewRequests.Nodes {
			if me != "" && strings.ToLower(rr.RequestedReviewer.Login) == me {
				waiting = append(waiting, pr)
				break
			}
		}
	}

	return []model.PRCategory{
		{Name: "Waiting For My Review", Items: waiting},
		{Name: "Assigned To Me", Items: assigned},
		{Name: "Created By Me", Items: created},
		{Name: "All Open", Items: all},
	}, nil
}

// FindOpenPRForBranch looks up an open PR matching the given head branch name.
func (c *Client) FindOpenPRForBranch(ctx context.Context, owner, repo, branch string) (int, error) {
	if branch == "" {
		return 0, nil
	}
	const q = `
query($owner: String!, $repo: String!, $head: String!) {
  repository(owner: $owner, name: $repo) {
    pullRequests(first: 1, states: [OPEN], headRefName: $head) {
      nodes { number }
    }
  }
}`
	var data struct {
		Repository struct {
			PullRequests struct {
				Nodes []struct {
					Number int `json:"number"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	if err := c.DoGraphQL(ctx, q, map[string]any{
		"owner": owner,
		"repo":  repo,
		"head":  branch,
	}, &data); err != nil {
		return 0, err
	}
	if len(data.Repository.PullRequests.Nodes) == 0 {
		return 0, nil
	}
	return data.Repository.PullRequests.Nodes[0].Number, nil
}

// FetchPRUnifiedDiff fetches the raw unified diff of a PR via GitHub REST.
func (c *Client) FetchPRUnifiedDiff(ctx context.Context, owner, repo string, number int) (string, error) {
	path := fmt.Sprintf("repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), number)
	b, err := c.DoREST(ctx, path, "application/vnd.github.v3.diff")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FetchCommitDiff fetches the unified diff for a specific commit SHA.
func (c *Client) FetchCommitDiff(ctx context.Context, owner, repo, sha string) (string, error) {
	path := fmt.Sprintf("repos/%s/%s/commits/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha))
	b, err := c.DoREST(ctx, path, "application/vnd.github.v3.diff")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// FetchRawFile fetches raw file content at a specific ref for expanding unchanged regions.
func (c *Client) FetchRawFile(ctx context.Context, owner, repo, ref, filePath string) (string, error) {
	path := fmt.Sprintf("repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(owner), url.PathEscape(repo), filePath, url.QueryEscape(ref))
	b, err := c.DoREST(ctx, path, "application/vnd.github.v3.raw")
	if err != nil {
		return "", err
	}
	return string(b), nil
}
