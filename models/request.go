package models

import (
	"time"

	"go.laravel.com/db"

	"app/drift"
	"app/lifecycle"
	"app/templating"
)

type RequestFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	SHA256  string `json:"sha256"`
}

// Request is one rendered instance of a template version and the PRs that track it.
type Request struct {
	ID                int64                   `json:"id"`
	TemplateID        int64                   `json:"template_id"`
	TemplateVersionID int64                   `json:"template_version_id"`
	RequesterID       int64                   `json:"requester_id"`
	Title             string                  `json:"title"`
	State             lifecycle.State         `json:"state"`
	Vars              db.JSON[map[string]any] `json:"vars"`
	BasePath          string                  `json:"base_path"`
	Files             db.JSON[[]RequestFile]  `json:"files"`
	Repo              string                  `json:"repo"`
	BaseBranch        string                  `json:"base_branch"`
	ConnectionID      int64                   `json:"connection_id"`
	Branch            *string                 `json:"branch"`
	PRNumber          *int                    `json:"pr_number" db:"pr_number"`
	PRURL             *string                 `json:"pr_url" db:"pr_url"`
	RemovalBranch     *string                 `json:"removal_branch"`
	RemovalPRNumber   *int                    `json:"removal_pr_number" db:"removal_pr_number"`
	RemovalPRURL      *string                 `json:"removal_pr_url" db:"removal_pr_url"`
	RemovalOpenedAt   *time.Time              `json:"removal_opened_at"`
	RemovalQueuedAt   *time.Time              `json:"removal_queued_at"`
	RemovalExpired    bool                    `json:"removal_expired" db:",default"`
	Modified          bool                    `json:"modified" db:",default"`
	DeletedExternally bool                    `json:"deleted_externally" db:",default"`
	RemovedExternally bool                    `json:"removed_externally" db:",default"`
	Drift             *db.JSON[drift.Result]  `json:"drift"`
	ExpiresAt         *time.Time              `json:"expires_at"`
	Reminded7dAt      *time.Time              `json:"reminded_7d_at" db:"reminded_7d_at"`
	Reminded1dAt      *time.Time              `json:"reminded_1d_at" db:"reminded_1d_at"`
	MergedAt          *time.Time              `json:"merged_at"`
	FinishedAt        *time.Time              `json:"finished_at"`
	CheckedAt         *time.Time              `json:"checked_at"`
	Error             *string                 `json:"error"`
	CreatedAt         time.Time               `json:"created_at"`
	UpdatedAt         time.Time               `json:"updated_at"`

	Template  *Template        `json:"template,omitzero" model:"belongs_to"`
	Requester *User            `json:"requester,omitzero" model:"belongs_to"`
	Version   *TemplateVersion `json:"version,omitzero" model:"belongs_to,foreign_key=template_version_id"`
}

func (r Request) Tracked() []drift.Tracked {
	out := make([]drift.Tracked, len(r.Files.V))
	for i, f := range r.Files.V {
		out[i] = drift.Tracked{Path: f.Path, SHA256: f.SHA256}
	}
	return out
}

func FilesFrom(rendered []templating.RenderedFile) []RequestFile {
	out := make([]RequestFile, len(rendered))
	for i, f := range rendered {
		out[i] = RequestFile{Path: f.Path, Content: f.Content, SHA256: drift.Sum(f.Content)}
	}
	return out
}

type EventKind string

const (
	StateChange  EventKind = "state"
	FlagEvent    EventKind = "flag"
	NoteEvent    EventKind = "note"
	Notification EventKind = "notification"
	ErrorEvent   EventKind = "error"
)

// RequestEvent is the audit log of a request.
type RequestEvent struct {
	ID        int64     `json:"id"`
	RequestID int64     `json:"request_id"`
	ActorID   *int64    `json:"actor_id"`
	Kind      EventKind `json:"kind"`
	FromState *string   `json:"from_state"`
	ToState   *string   `json:"to_state"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Actor *User `json:"actor,omitzero" model:"belongs_to,foreign_key=actor_id"`
}

// InboxItem is an in-app notice, such as an expiry reminder.
type InboxItem struct {
	ID        int64      `json:"id"`
	UserID    int64      `json:"user_id"`
	RequestID int64      `json:"request_id"`
	Kind      string     `json:"kind"`
	Message   string     `json:"message"`
	ReadAt    *time.Time `json:"read_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type AppSetting struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
