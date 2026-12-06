package store

import "time"

// ItemKind distinguishes archived pull requests from issues.
type ItemKind string

const (
	KindPR    ItemKind = "pr"
	KindIssue ItemKind = "issue"
)

// Label represents a GitHub issue or pull request label.
type Label struct {
	Name        string `json:"name"`
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
}

// CheckRun represents a CI check status or conclusion from statusCheckRollup.
type CheckRun struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	DetailsURL string `json:"details_url,omitempty"`
}

// TimelineEventKind identifies the type of chronological event on a PR or issue.
type TimelineEventKind string

const (
	EventComment       TimelineEventKind = "comment"
	EventReview        TimelineEventKind = "review"
	EventReviewComment TimelineEventKind = "review_comment"
	EventForcePush     TimelineEventKind = "force_push"
	EventCommit        TimelineEventKind = "commit"
	EventStateChange   TimelineEventKind = "state_change"
	EventEdit          TimelineEventKind = "edit"
)

// TimelineEvent is a unified chronological record for comments, reviews, commits, and force-pushes.
type TimelineEvent struct {
	ID                string            `json:"id,omitempty"`
	Kind              TimelineEventKind `json:"kind"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         *time.Time        `json:"updated_at,omitempty"`
	Actor             string            `json:"actor"`
	ActorType         string            `json:"actor_type,omitempty"`
	AuthorAssociation string            `json:"author_association,omitempty"`
	Body              string            `json:"body,omitempty"`
	BodyHTML          string            `json:"body_html,omitempty"`

	// Minimized / collapsed / outdated metadata (never hidden in replay).
	IsMinimized     bool   `json:"is_minimized,omitempty"`
	MinimizedReason string `json:"minimized_reason,omitempty"`
	IsOutdated      bool   `json:"is_outdated,omitempty"`
	IsResolved      bool   `json:"is_resolved,omitempty"`

	// Review / inline thread fields.
	ReviewState string `json:"review_state,omitempty"`
	ThreadID    string `json:"thread_id,omitempty"`
	Path        string `json:"path,omitempty"`
	Line        int    `json:"line,omitempty"`
	DiffHunk    string `json:"diff_hunk,omitempty"`

	// Force-push & commit fields.
	CommitOID     string `json:"commit_oid,omitempty"`
	BeforeCommit  string `json:"before_commit,omitempty"`
	AfterCommit   string `json:"after_commit,omitempty"`
	BeforeMessage string `json:"before_message,omitempty"`
	AfterMessage  string `json:"after_message,omitempty"`

	// State change detail (e.g. closed, merged, reopened, renamed, review_dismissed).
	Action string `json:"action,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Asset records a downloaded image or file referenced in markdown/HTML.
type Asset struct {
	OriginalURL string `json:"original_url"`
	LocalPath   string `json:"local_path,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	Error       string `json:"error,omitempty"`
}

// RedFlag records a lightweight static forensic finding.
type RedFlag struct {
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Snippet  string `json:"snippet,omitempty"`
}

// ArchivedItem is the canonical on-disk representation of an archived PR or issue.
type ArchivedItem struct {
	Kind              ItemKind        `json:"kind"`
	Owner             string          `json:"owner"`
	Repo              string          `json:"repo"`
	Number            int             `json:"number"`
	Title             string          `json:"title"`
	Body              string          `json:"body"`
	BodyHTML          string          `json:"body_html,omitempty"`
	State             string          `json:"state"`
	URL               string          `json:"url"`
	Author            string          `json:"author"`
	AuthorType        string          `json:"author_type,omitempty"`
	AuthorAssociation string          `json:"author_association,omitempty"`
	Labels            []Label         `json:"labels,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	ClosedAt          *time.Time      `json:"closed_at,omitempty"`
	MergedAt          *time.Time      `json:"merged_at,omitempty"`
	ArchivedAt        time.Time       `json:"archived_at"`

	// PR-specific metadata.
	HeadRef string     `json:"head_ref,omitempty"`
	BaseRef string     `json:"base_ref,omitempty"`
	HeadSHA string     `json:"head_sha,omitempty"`
	BaseSHA string     `json:"base_sha,omitempty"`
	IsFork  bool       `json:"is_fork,omitempty"`
	Checks  []CheckRun `json:"checks,omitempty"`

	Timeline []TimelineEvent `json:"timeline,omitempty"`
	Assets   []Asset         `json:"assets,omitempty"`
	Flags    []RedFlag       `json:"flags,omitempty"`
}
