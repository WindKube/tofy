package gitprovider

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Provider is everything Tofy needs from a git host. Repos are "owner/name".
type Provider interface {
	// CommitFiles creates branch from base and commits every change in one commit.
	CommitFiles(ctx context.Context, repo, base, branch, message string, changes []Change) error
	BranchExists(ctx context.Context, repo, branch string) (bool, error)
	OpenPR(ctx context.Context, repo string, pr NewPR) (PR, error)
	// FindOpenPR returns the open PR from head into base, if there is one.
	FindOpenPR(ctx context.Context, repo, base, head string) (PR, bool, error)
	ClosePR(ctx context.Context, repo string, number int, comment string) error
	GetPR(ctx context.Context, repo string, number int) (PR, error)
	// ReadFile returns exists=false, not an error, when the path is absent at ref.
	ReadFile(ctx context.Context, repo, ref, path string) (content []byte, exists bool, err error)
	CommitsTouching(ctx context.Context, repo, ref, path string, since time.Time) ([]Commit, error)
	// ParseWebhook verifies the signature over body and decodes the event.
	ParseWebhook(header http.Header, body []byte, secret string) (Event, error)
}

// Change writes Content at Path, or deletes Path when Delete is set.
type Change struct {
	Path    string
	Content string
	Delete  bool
}

type NewPR struct {
	Title     string
	Body      string
	Head      string
	Base      string
	Reviewers []string
	Labels    []string
}

type PR struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Open   bool   `json:"open"`
	Merged bool   `json:"merged"`
}

type Commit struct {
	SHA     string    `json:"sha"`
	Message string    `json:"message"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
}

type EventKind string

const (
	PullRequestEvent EventKind = "pull_request"
	PushEvent        EventKind = "push"
	PingEvent        EventKind = "ping"
	OtherEvent       EventKind = "other"
)

type Event struct {
	Kind EventKind
	Repo string

	PRNumber int
	PRClosed bool
	PRMerged bool

	Branch string
	Paths  []string
}

var ErrSignature = errors.New("webhook signature mismatch")
