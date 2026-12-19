package github

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dhanush/github-viewer/internal/diff"
	"github.com/dhanush/github-viewer/internal/model"
)

// PRProvider implements model.DiffSource, model.ReviewableSource, and model.OverviewSource for a GitHub PR.
type PRProvider struct {
	mu            sync.RWMutex
	client        *Client
	meta          model.PRMetadata
	files         []model.FileEntry
	allFiles      []model.FileEntry
	patches       map[string]string
	rawFileCache  map[string][]string
	threads       []model.ReviewThread
	pendingReview *model.PendingReview
	checks        []model.CheckRun
	commits       []model.CommitInfo
	activeCommit  string
}

// LoadPR fetches PR metadata, files, review threads, CI checks, commits, and unified diff concurrently.
func LoadPR(ctx context.Context, client *Client, owner, repo string, number int) (*PRProvider, error) {
	type detailRes struct {
		p   *PRProvider
		err error
	}
	type diffRes struct {
		raw string
		err error
	}

	dCh := make(chan detailRes, 1)
	uCh := make(chan diffRes, 1)

	go func() {
		p, err := fetchPRDetail(ctx, client, owner, repo, number)
		dCh <- detailRes{p: p, err: err}
	}()
	go func() {
		raw, err := client.FetchPRUnifiedDiff(ctx, owner, repo, number)
		uCh <- diffRes{raw: raw, err: err}
	}()

	dr := <-dCh
	ur := <-uCh
	if dr.err != nil {
		return nil, dr.err
	}
	p := dr.p
	if ur.err == nil && ur.raw != "" {
		p.patches = diff.SplitMultiFilePatches(ur.raw)
		for i := range p.files {
			if patch, ok := p.patches[p.files[i].Path]; ok {
				p.files[i].Patch = patch
			}
		}
		p.allFiles = append([]model.FileEntry(nil), p.files...)
	}
	return p, nil
}

func fetchPRDetail(ctx context.Context, client *Client, owner, repo string, number int) (*PRProvider, error) {
	const q = `
query($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $number) {
      id
      number
      title
      body
      state
      isDraft
      url
      mergeable
      reviewDecision
      additions
      deletions
      changedFiles
      createdAt
      updatedAt
      headRefName
      headRefOid
      baseRefName
      baseRefOid
      author { login }
      labels(first: 20) { nodes { name } }
      latestOpinionatedReviews(first: 20) {
        nodes {
          state
          author { login }
        }
      }
      pendingReviews: reviews(first: 5, states: [PENDING]) {
        nodes {
          id
          comments { totalCount }
        }
      }
      files(first: 100) {
        nodes {
          path
          additions
          deletions
          changeType
          viewerViewedState
        }
      }
      reviewThreads(first: 100) {
        nodes {
          id
          path
          line
          startLine
          diffSide
          isResolved
          isOutdated
          comments(first: 50) {
            nodes {
              id
              body
              createdAt
              updatedAt
              url
              state
              author { login }
            }
          }
        }
      }
      commits(first: 100) {
        nodes {
          commit {
            oid
            abbreviatedOid
            messageHeadline
            committedDate
            additions
            deletions
            author { name user { login } }
            statusCheckRollup {
              contexts(first: 50) {
                nodes {
                  ... on CheckRun {
                    name
                    status
                    conclusion
                    detailsUrl
                  }
                  ... on StatusContext {
                    context
                    state
                    targetUrl
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}`
	var data struct {
		Repository struct {
			PullRequest struct {
				ID             string    `json:"id"`
				Number         int       `json:"number"`
				Title          string    `json:"title"`
				Body           string    `json:"body"`
				State          string    `json:"state"`
				IsDraft        bool      `json:"isDraft"`
				URL            string    `json:"url"`
				Mergeable      string    `json:"mergeable"`
				ReviewDecision string    `json:"reviewDecision"`
				Additions      int       `json:"additions"`
				Deletions      int       `json:"deletions"`
				ChangedFiles   int       `json:"changedFiles"`
				CreatedAt      time.Time `json:"createdAt"`
				UpdatedAt      time.Time `json:"updatedAt"`
				HeadRefName    string    `json:"headRefName"`
				HeadRefOid     string    `json:"headRefOid"`
				BaseRefName    string    `json:"baseRefName"`
				BaseRefOid     string    `json:"baseRefOid"`
				Author         struct {
					Login string `json:"login"`
				} `json:"author"`
				Labels struct {
					Nodes []struct {
						Name string `json:"name"`
					} `json:"nodes"`
				} `json:"labels"`
				LatestOpinionatedReviews struct {
					Nodes []struct {
						State  string `json:"state"`
						Author struct {
							Login string `json:"login"`
						} `json:"author"`
					} `json:"nodes"`
				} `json:"latestOpinionatedReviews"`
				PendingReviews struct {
					Nodes []struct {
						ID       string `json:"id"`
						Comments struct {
							TotalCount int `json:"totalCount"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"pendingReviews"`
				Files struct {
					Nodes []struct {
						Path              string `json:"path"`
						Additions         int    `json:"additions"`
						Deletions         int    `json:"deletions"`
						ChangeType        string `json:"changeType"`
						ViewerViewedState string `json:"viewerViewedState"`
					} `json:"nodes"`
				} `json:"files"`
				ReviewThreads struct {
					Nodes []struct {
						ID         string `json:"id"`
						Path       string `json:"path"`
						Line       int    `json:"line"`
						StartLine  int    `json:"startLine"`
						DiffSide   string `json:"diffSide"`
						IsResolved bool   `json:"isResolved"`
						IsOutdated bool   `json:"isOutdated"`
						Comments   struct {
							Nodes []struct {
								ID        string    `json:"id"`
								Body      string    `json:"body"`
								CreatedAt time.Time `json:"createdAt"`
								UpdatedAt time.Time `json:"updatedAt"`
								URL       string    `json:"url"`
								State     string    `json:"state"`
								Author    struct {
									Login string `json:"login"`
								} `json:"author"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
				Commits struct {
					Nodes []struct {
						Commit struct {
							Oid             string    `json:"oid"`
							AbbreviatedOid  string    `json:"abbreviatedOid"`
							MessageHeadline string    `json:"messageHeadline"`
							CommittedDate   time.Time `json:"committedDate"`
							Additions       int       `json:"additions"`
							Deletions       int       `json:"deletions"`
							Author          struct {
								Name string `json:"name"`
								User struct {
									Login string `json:"login"`
								} `json:"user"`
							} `json:"author"`
							StatusCheckRollup *struct {
								Contexts struct {
									Nodes []struct {
										Name       string `json:"name"`
										Status     string `json:"status"`
										Conclusion string `json:"conclusion"`
										DetailsURL string `json:"detailsUrl"`
										Context    string `json:"context"`
										State      string `json:"state"`
										TargetURL  string `json:"targetUrl"`
									} `json:"nodes"`
								} `json:"contexts"`
							} `json:"statusCheckRollup"`
						} `json:"commit"`
					} `json:"nodes"`
				} `json:"commits"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}

	if err := client.DoGraphQL(ctx, q, map[string]any{
		"owner":  owner,
		"repo":   repo,
		"number": number,
	}, &data); err != nil {
		return nil, err
	}

	pr := data.Repository.PullRequest
	if pr.ID == "" {
		return nil, fmt.Errorf("pull request %s/%s#%d not found", owner, repo, number)
	}

	labels := make([]string, 0, len(pr.Labels.Nodes))
	for _, l := range pr.Labels.Nodes {
		labels = append(labels, l.Name)
	}
	reviewers := make([]model.ReviewerInfo, 0, len(pr.LatestOpinionatedReviews.Nodes))
	for _, r := range pr.LatestOpinionatedReviews.Nodes {
		reviewers = append(reviewers, model.ReviewerInfo{
			Login: r.Author.Login,
			State: r.State,
		})
	}

	var pending *model.PendingReview
	if len(pr.PendingReviews.Nodes) > 0 {
		pending = &model.PendingReview{
			ID:           pr.PendingReviews.Nodes[0].ID,
			CommentCount: pr.PendingReviews.Nodes[0].Comments.TotalCount,
		}
	}

	commentCounts := make(map[string]int)
	threads := make([]model.ReviewThread, 0, len(pr.ReviewThreads.Nodes))
	for _, th := range pr.ReviewThreads.Nodes {
		side := model.SideRight
		if th.DiffSide == "LEFT" {
			side = model.SideLeft
		}
		isPend := false
		comments := make([]model.ReviewComment, 0, len(th.Comments.Nodes))
		for _, c := range th.Comments.Nodes {
			cPend := strings.EqualFold(c.State, "PENDING")
			if cPend {
				isPend = true
			}
			comments = append(comments, model.ReviewComment{
				ID:        c.ID,
				Author:    c.Author.Login,
				Body:      c.Body,
				CreatedAt: c.CreatedAt,
				UpdatedAt: c.UpdatedAt,
				IsPending: cPend,
				URL:       c.URL,
			})
		}
		threads = append(threads, model.ReviewThread{
			ID:         th.ID,
			Path:       th.Path,
			Side:       side,
			StartLine:  th.StartLine,
			Line:       th.Line,
			IsResolved: th.IsResolved,
			IsOutdated: th.IsOutdated,
			IsPending:  isPend,
			Comments:   comments,
		})
		commentCounts[th.Path]++
	}

	files := make([]model.FileEntry, 0, len(pr.Files.Nodes))
	for _, f := range pr.Files.Nodes {
		files = append(files, model.FileEntry{
			Path:         f.Path,
			Status:       mapChangeType(f.ChangeType),
			Additions:    f.Additions,
			Deletions:    f.Deletions,
			Viewed:       f.ViewerViewedState == "VIEWED",
			CommentCount: commentCounts[f.Path],
		})
	}

	commits := make([]model.CommitInfo, 0, len(pr.Commits.Nodes))
	var checks []model.CheckRun
	for i, cn := range pr.Commits.Nodes {
		cm := cn.Commit
		author := cm.Author.User.Login
		if author == "" {
			author = cm.Author.Name
		}
		commits = append(commits, model.CommitInfo{
			SHA:       cm.Oid,
			ShortSHA:  cm.AbbreviatedOid,
			Message:   cm.MessageHeadline,
			Author:    author,
			CreatedAt: cm.CommittedDate,
			Additions: cm.Additions,
			Deletions: cm.Deletions,
		})
		// Take status checks from the latest commit.
		if i == len(pr.Commits.Nodes)-1 && cm.StatusCheckRollup != nil {
			for _, ck := range cm.StatusCheckRollup.Contexts.Nodes {
				if ck.Name != "" {
					checks = append(checks, model.CheckRun{
						Name:       ck.Name,
						Status:     mapCheckStatus(ck.Status, ck.Conclusion),
						Conclusion: ck.Conclusion,
						DetailsURL: ck.DetailsURL,
					})
				} else if ck.Context != "" {
					checks = append(checks, model.CheckRun{
						Name:       ck.Context,
						Status:     mapStatusState(ck.State),
						Conclusion: ck.State,
						DetailsURL: ck.TargetURL,
					})
				}
			}
		}
	}

	meta := model.PRMetadata{
		ID:             pr.ID,
		Number:         pr.Number,
		Owner:          owner,
		Repo:           repo,
		Title:          pr.Title,
		Body:           pr.Body,
		Author:         pr.Author.Login,
		State:          pr.State,
		IsDraft:        pr.IsDraft,
		HeadRef:        pr.HeadRefName,
		HeadSHA:        pr.HeadRefOid,
		BaseRef:        pr.BaseRefName,
		BaseSHA:        pr.BaseRefOid,
		Mergeable:      pr.Mergeable,
		ReviewDecision: pr.ReviewDecision,
		Labels:         labels,
		Reviewers:      reviewers,
		Additions:      pr.Additions,
		Deletions:      pr.Deletions,
		ChangedFiles:   pr.ChangedFiles,
		CreatedAt:      pr.CreatedAt,
		UpdatedAt:      pr.UpdatedAt,
		URL:            pr.URL,
	}

	return &PRProvider{
		client:        client,
		meta:          meta,
		files:         files,
		allFiles:      append([]model.FileEntry(nil), files...),
		patches:       make(map[string]string),
		rawFileCache:  make(map[string][]string),
		threads:       threads,
		pendingReview: pending,
		checks:        checks,
		commits:       commits,
	}, nil
}

func (p *PRProvider) Title() string {
	return fmt.Sprintf("#%d %s", p.meta.Number, p.meta.Title)
}

func (p *PRProvider) Subtitle() string {
	return fmt.Sprintf("%s/%s", p.meta.Owner, p.meta.Repo)
}

func (p *PRProvider) IsGitHub() bool      { return true }
func (p *PRProvider) BranchLabel() string { return fmt.Sprintf("%s ← %s", p.meta.BaseRef, p.meta.HeadRef) }

func (p *PRProvider) Files() []model.FileEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]model.FileEntry, len(p.files))
	copy(out, p.files)
	return out
}

func (p *PRProvider) LoadPatch(_ context.Context, path string) (string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.patches[path], nil
}

func (p *PRProvider) LoadFileLines(ctx context.Context, path string, side model.DiffSide, startLine, endLine int) ([]string, error) {
	if startLine < 1 {
		startLine = 1
	}
	ref := p.meta.HeadSHA
	if side == model.SideLeft {
		ref = p.meta.BaseSHA
	}
	cacheKey := ref + ":" + path
	p.mu.RLock()
	all, ok := p.rawFileCache[cacheKey]
	p.mu.RUnlock()

	if !ok {
		raw, err := p.client.FetchRawFile(ctx, p.meta.Owner, p.meta.Repo, ref, path)
		if err != nil {
			return nil, err
		}
		all = strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
		p.mu.Lock()
		p.rawFileCache[cacheKey] = all
		p.mu.Unlock()
	}

	if startLine > len(all) {
		return nil, nil
	}
	if endLine > len(all) {
		endLine = len(all)
	}
	return all[startLine-1 : endLine], nil
}

// --- ReviewableSource implementation ---

func (p *PRProvider) ThreadsForFile(path string) []model.ReviewThread {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var out []model.ReviewThread
	for _, th := range p.threads {
		if th.Path == path {
			out = append(out, th)
		}
	}
	return out
}

func (p *PRProvider) AllThreads() []model.ReviewThread {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]model.ReviewThread, len(p.threads))
	copy(out, p.threads)
	return out
}

func (p *PRProvider) PendingReview() *model.PendingReview {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.pendingReview == nil {
		return nil
	}
	cp := *p.pendingReview
	return &cp
}

func (p *PRProvider) ToggleViewed(ctx context.Context, path string, viewed bool) error {
	mut := `mutation($prId: ID!, $path: String!) { markFileAsViewed(input: {pullRequestId: $prId, path: $path}) { clientMutationId } }`
	if !viewed {
		mut = `mutation($prId: ID!, $path: String!) { unmarkFileAsViewed(input: {pullRequestId: $prId, path: $path}) { clientMutationId } }`
	}
	if err := p.client.DoGraphQL(ctx, mut, map[string]any{
		"prId": p.meta.ID,
		"path": path,
	}, nil); err != nil {
		return err
	}
	p.mu.Lock()
	for i := range p.files {
		if p.files[i].Path == path {
			p.files[i].Viewed = viewed
		}
	}
	for i := range p.allFiles {
		if p.allFiles[i].Path == path {
			p.allFiles[i].Viewed = viewed
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *PRProvider) AddComment(ctx context.Context, path string, side model.DiffSide, startLine, line int, body string, asReview bool) (model.ReviewThread, error) {
	var reviewID string
	if asReview {
		p.mu.RLock()
		if p.pendingReview != nil {
			reviewID = p.pendingReview.ID
		}
		p.mu.RUnlock()
		if reviewID == "" {
			const startMut = `mutation($prId: ID!) { addPullRequestReview(input: {pullRequestId: $prId}) { pullRequestReview { id } } }`
			var res struct {
				AddPullRequestReview struct {
					PullRequestReview struct {
						ID string `json:"id"`
					} `json:"pullRequestReview"`
				} `json:"addPullRequestReview"`
			}
			if err := p.client.DoGraphQL(ctx, startMut, map[string]any{"prId": p.meta.ID}, &res); err != nil {
				return model.ReviewThread{}, err
			}
			reviewID = res.AddPullRequestReview.PullRequestReview.ID
			p.mu.Lock()
			p.pendingReview = &model.PendingReview{ID: reviewID, CommentCount: 0}
			p.mu.Unlock()
		}
	}

	input := map[string]any{
		"pullRequestId": p.meta.ID,
		"path":          path,
		"line":          line,
		"side":          string(side),
		"body":          body,
	}
	if startLine > 0 && startLine != line {
		input["startLine"] = startLine
		input["startSide"] = string(side)
	}
	if reviewID != "" {
		input["pullRequestReviewId"] = reviewID
	}

	const mut = `
mutation($input: AddPullRequestReviewThreadInput!) {
  addPullRequestReviewThread(input: $input) {
    thread {
      id
      path
      line
      startLine
      diffSide
      isResolved
      comments(first: 5) {
        nodes {
          id
          body
          createdAt
          state
          author { login }
        }
      }
    }
  }
}`
	var res struct {
		AddPullRequestReviewThread struct {
			Thread struct {
				ID        string `json:"id"`
				Path      string `json:"path"`
				Line      int    `json:"line"`
				StartLine int    `json:"startLine"`
				DiffSide  string `json:"diffSide"`
				Comments  struct {
					Nodes []struct {
						ID        string    `json:"id"`
						Body      string    `json:"body"`
						CreatedAt time.Time `json:"createdAt"`
						State     string    `json:"state"`
						Author    struct {
							Login string `json:"login"`
						} `json:"author"`
					} `json:"nodes"`
				} `json:"comments"`
			} `json:"thread"`
		} `json:"addPullRequestReviewThread"`
	}
	if err := p.client.DoGraphQL(ctx, mut, map[string]any{"input": input}, &res); err != nil {
		return model.ReviewThread{}, err
	}

	t := res.AddPullRequestReviewThread.Thread
	th := model.ReviewThread{
		ID:        t.ID,
		Path:      t.Path,
		Side:      side,
		StartLine: t.StartLine,
		Line:      t.Line,
		IsPending: asReview,
	}
	for _, c := range t.Comments.Nodes {
		th.Comments = append(th.Comments, model.ReviewComment{
			ID:        c.ID,
			Author:    c.Author.Login,
			Body:      c.Body,
			CreatedAt: c.CreatedAt,
			IsPending: asReview || strings.EqualFold(c.State, "PENDING"),
		})
	}

	p.mu.Lock()
	p.threads = append(p.threads, th)
	if asReview && p.pendingReview != nil {
		p.pendingReview.CommentCount++
	}
	for i := range p.files {
		if p.files[i].Path == path {
			p.files[i].CommentCount++
		}
	}
	p.mu.Unlock()
	return th, nil
}

func (p *PRProvider) ReplyThread(ctx context.Context, threadID, body string) (model.ReviewComment, error) {
	const mut = `
mutation($threadId: ID!, $body: String!) {
  addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $threadId, body: $body}) {
    comment {
      id
      body
      createdAt
      author { login }
    }
  }
}`
	var res struct {
		AddPullRequestReviewThreadReply struct {
			Comment struct {
				ID        string    `json:"id"`
				Body      string    `json:"body"`
				CreatedAt time.Time `json:"createdAt"`
				Author    struct {
					Login string `json:"login"`
				} `json:"author"`
			} `json:"comment"`
		} `json:"addPullRequestReviewThreadReply"`
	}
	if err := p.client.DoGraphQL(ctx, mut, map[string]any{
		"threadId": threadID,
		"body":     body,
	}, &res); err != nil {
		return model.ReviewComment{}, err
	}

	c := res.AddPullRequestReviewThreadReply.Comment
	rc := model.ReviewComment{
		ID:        c.ID,
		Author:    c.Author.Login,
		Body:      c.Body,
		CreatedAt: c.CreatedAt,
	}

	p.mu.Lock()
	for i := range p.threads {
		if p.threads[i].ID == threadID {
			p.threads[i].Comments = append(p.threads[i].Comments, rc)
			break
		}
	}
	p.mu.Unlock()
	return rc, nil
}

func (p *PRProvider) ResolveThread(ctx context.Context, threadID string, resolve bool) error {
	mut := `mutation($id: ID!) { resolveReviewThread(input: {threadId: $id}) { thread { isResolved } } }`
	if !resolve {
		mut = `mutation($id: ID!) { unresolveReviewThread(input: {threadId: $id}) { thread { isResolved } } }`
	}
	if err := p.client.DoGraphQL(ctx, mut, map[string]any{"id": threadID}, nil); err != nil {
		return err
	}
	p.mu.Lock()
	for i := range p.threads {
		if p.threads[i].ID == threadID {
			p.threads[i].IsResolved = resolve
			break
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *PRProvider) SubmitReview(ctx context.Context, event model.ReviewEvent, body string) error {
	p.mu.RLock()
	pending := p.pendingReview
	p.mu.RUnlock()

	if pending != nil && pending.ID != "" {
		const mut = `mutation($reviewId: ID!, $event: PullRequestReviewEvent!, $body: String) {
  submitPullRequestReview(input: {pullRequestReviewId: $reviewId, event: $event, body: $body}) {
    pullRequestReview { state }
  }
}`
		if err := p.client.DoGraphQL(ctx, mut, map[string]any{
			"reviewId": pending.ID,
			"event":    string(event),
			"body":     body,
		}, nil); err != nil {
			return err
		}
		p.mu.Lock()
		p.pendingReview = nil
		for i := range p.threads {
			p.threads[i].IsPending = false
			for j := range p.threads[i].Comments {
				p.threads[i].Comments[j].IsPending = false
			}
		}
		p.mu.Unlock()
		return nil
	}

	const mut = `mutation($prId: ID!, $event: PullRequestReviewEvent!, $body: String) {
  addPullRequestReview(input: {pullRequestId: $prId, event: $event, body: $body}) {
    pullRequestReview { state }
  }
}`
	return p.client.DoGraphQL(ctx, mut, map[string]any{
		"prId":  p.meta.ID,
		"event": string(event),
		"body":  body,
	}, nil)
}

// --- OverviewSource implementation ---

func (p *PRProvider) Metadata() model.PRMetadata { return p.meta }
func (p *PRProvider) Checks() []model.CheckRun   { return p.checks }
func (p *PRProvider) Commits() []model.CommitInfo { return p.commits }
func (p *PRProvider) ActiveCommitSHA() string     { return p.activeCommit }

func (p *PRProvider) FilterByCommit(ctx context.Context, sha string) ([]model.FileEntry, error) {
	if sha == "" {
		p.mu.Lock()
		p.activeCommit = ""
		p.files = append([]model.FileEntry(nil), p.allFiles...)
		p.mu.Unlock()
		return p.Files(), nil
	}
	raw, err := p.client.FetchCommitDiff(ctx, p.meta.Owner, p.meta.Repo, sha)
	if err != nil {
		return nil, err
	}
	parsed := diff.ParseUnifiedDiff(raw)
	patches := diff.SplitMultiFilePatches(raw)
	files := make([]model.FileEntry, 0, len(parsed))
	for _, fd := range parsed {
		files = append(files, model.FileEntry{
			Path:      fd.Path,
			OldPath:   fd.OldPath,
			Status:    fd.Status,
			Additions: fd.Additions,
			Deletions: fd.Deletions,
			IsBinary:  fd.IsBinary,
			Patch:     patches[fd.Path],
		})
	}
	p.mu.Lock()
	p.activeCommit = sha
	p.files = files
	for k, v := range patches {
		p.patches[k] = v
	}
	p.mu.Unlock()
	return p.Files(), nil
}

func mapChangeType(ct string) model.FileStatus {
	switch strings.ToUpper(ct) {
	case "ADDED":
		return model.StatusAdded
	case "DELETED":
		return model.StatusDeleted
	case "RENAMED":
		return model.StatusRenamed
	case "COPIED":
		return model.StatusCopied
	default:
		return model.StatusModified
	}
}

func mapCheckStatus(status, conclusion string) model.CheckStatus {
	if strings.ToUpper(status) != "COMPLETED" {
		return model.CheckPending
	}
	switch strings.ToUpper(conclusion) {
	case "SUCCESS":
		return model.CheckSuccess
	case "FAILURE", "TIMED_OUT", "ACTION_REQUIRED":
		return model.CheckFailure
	default:
		return model.CheckNeutral
	}
}

func mapStatusState(state string) model.CheckStatus {
	switch strings.ToUpper(state) {
	case "SUCCESS":
		return model.CheckSuccess
	case "FAILURE", "ERROR":
		return model.CheckFailure
	case "PENDING":
		return model.CheckPending
	default:
		return model.CheckNeutral
	}
}
