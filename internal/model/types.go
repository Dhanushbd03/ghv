package model

import (
	"context"
	"time"
)

// FileStatus represents the git change type of a file.
type FileStatus string

const (
	StatusModified  FileStatus = "M"
	StatusAdded     FileStatus = "A"
	StatusDeleted   FileStatus = "D"
	StatusRenamed    FileStatus = "R"
	StatusCopied     FileStatus = "C"
	StatusUntracked  FileStatus = "U"
	StatusConflicted FileStatus = "!"
	StatusUnknown    FileStatus = "?"
)

// DiffSide identifies which side of a diff a line belongs to.
type DiffSide string

const (
	SideLeft  DiffSide = "LEFT"
	SideRight DiffSide = "RIGHT"
)

// LineKind classifies a line inside a diff hunk.
type LineKind int

const (
	LineContext LineKind = iota
	LineAdded
	LineRemoved
	LineFiller // Diagonal-hatch spacer in side-by-side mode
)

// FileEntry represents a changed file in a PR or local git diff.
type FileEntry struct {
	Path         string
	OldPath      string // Non-empty for renames
	Section      string // Optional VS Code sidebar group: e.g. "Staged Changes" or "Changes"
	Status       FileStatus
	Additions    int
	Deletions    int
	IsBinary      bool
	Viewed        bool
	CommentCount  int
	ConflictCount int    // Number of unresolved merge conflict blocks in the file
	Patch         string // Raw unified diff patch for this file (may be lazy-loaded)
}

// Key uniquely identifies this file entry (differentiating staged vs unstaged copies of the same path).
func (f FileEntry) Key() string {
	if f.Section != "" {
		return f.Section + "\x00" + f.Path
	}
	return f.Path
}

// DisplayName returns the basename or rename label.
func (f FileEntry) DisplayName() string {
	return f.Path
}

// DiffLine is a single line within a diff hunk.
type DiffLine struct {
	Kind    LineKind
	OldNum  int // 0 if not present on old side
	NewNum  int // 0 if not present on new side
	Content string
}

// DiffHunk represents a contiguous changed hunk in a file.
type DiffHunk struct {
	Header   string // e.g. "@@ -40,6 +40,8 @@ func Refresh()"
	OldStart int
	OldCount int
	NewStart int
	NewCount int
	Lines    []DiffLine
}

// FileDiff is the parsed representation of a file's unified diff.
type FileDiff struct {
	Path      string
	OldPath   string
	Status    FileStatus
	IsBinary  bool
	Additions int
	Deletions int
	Hunks     []DiffHunk
}

// ReviewComment is a single comment inside a PR review thread.
type ReviewComment struct {
	ID        string
	Author    string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
	IsPending bool
	URL       string
}

// ReviewThread is an inline discussion thread attached to a line or range in a file.
type ReviewThread struct {
	ID         string
	Path       string
	Side       DiffSide
	StartLine  int // 0 for single-line comments
	Line       int
	IsResolved bool
	IsOutdated bool
	IsPending  bool
	Comments   []ReviewComment
}

// PendingReview represents an in-progress batched PR review.
type PendingReview struct {
	ID           string
	CommentCount int
}

// ReviewEvent is the verdict submitted when finishing a PR review.
type ReviewEvent string

const (
	ReviewCommentEvent ReviewEvent = "COMMENT"
	ReviewApprove      ReviewEvent = "APPROVE"
	ReviewRequestChgs  ReviewEvent = "REQUEST_CHANGES"
)

// CheckStatus represents the state of a CI check run.
type CheckStatus string

const (
	CheckSuccess CheckStatus = "SUCCESS"
	CheckFailure CheckStatus = "FAILURE"
	CheckPending CheckStatus = "PENDING"
	CheckNeutral CheckStatus = "NEUTRAL"
)

// CheckRun represents a single CI check or commit status.
type CheckRun struct {
	Name       string
	Status     CheckStatus
	Conclusion string
	DetailsURL string
	Duration   string
}

// CommitInfo describes a commit in a PR or git range.
type CommitInfo struct {
	SHA       string
	ShortSHA  string
	Message   string
	Author    string
	CreatedAt time.Time
	Additions int
	Deletions int
}

// PRSummary is a compact pull request entry for the PR Explorer sidebar.
type PRSummary struct {
	Number         int
	Title          string
	Author         string
	State          string // OPEN, CLOSED, MERGED
	IsDraft        bool
	HeadRef        string
	BaseRef        string
	ReviewDecision string // APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, ""
	Labels         []string
	Additions      int
	Deletions      int
	ChangedFiles   int
	UpdatedAt      time.Time
	URL            string
}

// PRCategory groups PRs in the VS Code PR Explorer sidebar.
type PRCategory struct {
	Name  string
	Items []PRSummary
}

// ReviewerInfo represents a requested or participating reviewer.
type ReviewerInfo struct {
	Login string
	State string // APPROVED, CHANGES_REQUESTED, COMMENTED, PENDING
}

// PRMetadata holds full pull request overview metadata.
type PRMetadata struct {
	ID             string
	Number         int
	Owner          string
	Repo           string
	Title          string
	Body           string
	Author         string
	State          string
	IsDraft        bool
	HeadRef        string
	HeadSHA        string
	BaseRef        string
	BaseSHA        string
	Mergeable      string
	ReviewDecision string
	Labels         []string
	Reviewers      []ReviewerInfo
	Additions      int
	Deletions      int
	ChangedFiles   int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	URL            string
}

// SearchMatch represents a single search hit across changed files.
type SearchMatch struct {
	Path    string
	LineNum int
	Side    DiffSide
	Text    string
}

// DiffSource is the unified interface implemented by both GitHub PRs and Local Git diffs.
type DiffSource interface {
	Title() string
	Subtitle() string
	IsGitHub() bool
	BranchLabel() string
	Files() []FileEntry
	LoadPatch(ctx context.Context, path string) (string, error)
	LoadFileLines(ctx context.Context, path string, side DiffSide, startLine, endLine int) ([]string, error)
}

// ReviewableSource is optionally implemented by sources that support GitHub PR reviews.
type ReviewableSource interface {
	ThreadsForFile(path string) []ReviewThread
	AllThreads() []ReviewThread
	PendingReview() *PendingReview
	ToggleViewed(ctx context.Context, path string, viewed bool) error
	AddComment(ctx context.Context, path string, side DiffSide, startLine, line int, body string, asReview bool) (ReviewThread, error)
	ReplyThread(ctx context.Context, threadID, body string) (ReviewComment, error)
	ResolveThread(ctx context.Context, threadID string, resolve bool) error
	SubmitReview(ctx context.Context, event ReviewEvent, body string) error
}

// OverviewSource is optionally implemented by sources that provide PR metadata, CI checks, and commits.
type OverviewSource interface {
	Metadata() PRMetadata
	Checks() []CheckRun
	Commits() []CommitInfo
	FilterByCommit(ctx context.Context, sha string) ([]FileEntry, error)
	ActiveCommitSHA() string
}

// StageableSource is optionally implemented by local git sources to stage/unstage and edit files.
type StageableSource interface {
	StageFile(ctx context.Context, path string) error
	UnstageFile(ctx context.Context, path string) error
	StageAll(ctx context.Context) error
	UnstageAll(ctx context.Context) error
	Reload(ctx context.Context) error
	ResolveAbsPath(relPath string) string
}
