package store

import "time"

type IssueStatus string

const (
	IssueOpen       IssueStatus = "open"
	IssueInProgress IssueStatus = "in_progress"
	IssueDone       IssueStatus = "done"
	IssueClosed     IssueStatus = "closed"
)

type IssuePriority string

const (
	PriorityLow    IssuePriority = "low"
	PriorityMedium IssuePriority = "medium"
	PriorityHigh   IssuePriority = "high"
	PriorityUrgent IssuePriority = "urgent"
)

type Issue struct {
	Number      int64         `json:"number"`
	Key         string        `json:"key"`
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Status      IssueStatus   `json:"status"`
	Priority    IssuePriority `json:"priority"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
	Version     int64         `json:"version"`
}

type CommentAuthorKind string

const (
	CommentAuthorUser  CommentAuthorKind = "user"
	CommentAuthorAgent CommentAuthorKind = "agent"
)

type IssueComment struct {
	ID         string            `json:"id"`
	IssueID    string            `json:"issueId"`
	Body       string            `json:"body"`
	AuthorKind CommentAuthorKind `json:"authorKind"`
	AuthorName string            `json:"authorName"`
	CreatedAt  time.Time         `json:"createdAt"`
}

type CommentAuthor struct {
	Kind CommentAuthorKind
	Name string
}

type CreateIssueInput struct {
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Status      IssueStatus   `json:"status"`
	Priority    IssuePriority `json:"priority"`
}

type UpdateIssueInput struct {
	Title       *string        `json:"title"`
	Description *string        `json:"description"`
	Status      *IssueStatus   `json:"status"`
	Priority    *IssuePriority `json:"priority"`
	Version     int64          `json:"version"`
}

type ScratchpadEntry struct {
	ID        string    `json:"id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Version   int64     `json:"version"`
}

type CreateScratchpadInput struct {
	Body string `json:"body"`
}

type UpdateScratchpadInput struct {
	Body    string `json:"body"`
	Version int64  `json:"version"`
}

type StoredFile struct {
	ID        string    `json:"id"`
	Path      string    `json:"path"`
	Content   string    `json:"content"`
	MediaType string    `json:"mediaType"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Version   int64     `json:"version"`
}

type SearchResult struct {
	ResourceType string  `json:"resourceType"`
	ResourceID   string  `json:"resourceId"`
	IssueKey     string  `json:"issueKey,omitempty"`
	Title        string  `json:"title"`
	Snippet      string  `json:"snippet"`
	Score        float64 `json:"score"`
}

type CreateFileInput struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	MediaType string `json:"mediaType"`
}

type UpdateFileInput struct {
	Path      *string `json:"path"`
	Content   *string `json:"content"`
	MediaType *string `json:"mediaType"`
	Version   int64   `json:"version"`
}
