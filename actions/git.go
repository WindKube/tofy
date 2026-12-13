package actions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/clock"
	"app/drift"
	"app/gitprovider"
	"app/lifecycle"
	"app/models"
	"app/services"
)

var retry = queue.Options{Tries: 4, Backoff: []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute}, Timeout: 2 * time.Minute}

// OpenPR commits a pending request's files on a new branch and opens the creation PR.
type OpenPR struct {
	RequestID int64
}

func (OpenPR) JobName() string           { return "tofy.open_pr" }
func (OpenPR) JobOptions() queue.Options { return retry }
func (j OpenPR) Failed(ctx context.Context, err error) error {
	if req, findErr := model.Find[models.Request](ctx, j.RequestID); findErr == nil && req.State == lifecycle.Pending {
		_ = fail(ctx, &req, err)
		return Move(ctx, &req, lifecycle.Failed, nil, "Opening the pull request failed.", nil)
	}
	return nil
}

func (j OpenPR) Handle(ctx context.Context) error {
	req, err := model.Query[models.Request]().With("version", "requester").Find(ctx, j.RequestID)
	if err != nil {
		return err
	}
	if req.State != lifecycle.Pending {
		return nil
	}
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	spec := req.Version.Spec.V
	branch := fmt.Sprintf("tofy/request-%d-%s", req.ID, suffix())
	changes := make([]gitprovider.Change, len(req.Files.V))
	for i, f := range req.Files.V {
		changes[i] = gitprovider.Change{Path: f.Path, Content: f.Content}
	}
	message := fmt.Sprintf("%s\n\nTofy request #%d by %s", req.Title, req.ID, req.Requester.Email)
	if err := git.CommitFiles(ctx, req.Repo, req.BaseBranch, branch, message, changes); err != nil {
		return fail(ctx, &req, fmt.Errorf("committing files: %w", err))
	}
	pr, err := git.OpenPR(ctx, req.Repo, gitprovider.NewPR{
		Title:     req.Title,
		Body:      creationBody(ctx, req, spec.PullRequest.Body),
		Head:      branch,
		Base:      req.BaseBranch,
		Reviewers: spec.PullRequest.Reviewers,
		Labels:    spec.PullRequest.Labels,
	})
	if err != nil {
		return fail(ctx, &req, fmt.Errorf("opening the pull request: %w", err))
	}
	err = Move(ctx, &req, lifecycle.PROpen, nil, fmt.Sprintf("Opened PR #%d.", pr.Number), db.Values{
		"branch": branch, "pr_number": pr.Number, "pr_url": pr.URL, "error": nil,
	})
	if err != nil {
		return err
	}
	Notify(ctx, &req, "pr_opened")
	return nil
}

func creationBody(ctx context.Context, req models.Request, rendered string) string {
	var b strings.Builder
	if rendered = strings.TrimSpace(rendered); rendered != "" {
		b.WriteString(rendered + "\n\n")
	}
	fmt.Fprintf(&b, "Requested by %s through [Tofy request #%d](%s).\n\n", req.Requester.Email, req.ID, RequestURL(ctx, req.ID))
	if req.ExpiresAt != nil {
		fmt.Fprintf(&b, "Expires %s: Tofy will open a PR removing these files.\n\n", req.ExpiresAt.UTC().Format("2006-01-02"))
	}
	b.WriteString("Files:\n")
	for _, f := range req.Files.V {
		fmt.Fprintf(&b, "- `%s`\n", f.Path)
	}
	return b.String()
}

func RequestURL(ctx context.Context, id int64) string {
	return strings.TrimRight(config.From(ctx).App.URL, "/") + fmt.Sprintf("/requests/%d", id)
}

// Remove ends a request: it cancels one that is not merged yet, and opens a PR
// deleting the recorded files of an active one.
type Remove struct {
	RequestID int64
	ActorID   *int64
	Reason    string
}

func (Remove) JobName() string           { return "tofy.remove" }
func (Remove) JobOptions() queue.Options { return retry }

func (j Remove) Handle(ctx context.Context) error {
	req, err := model.Query[models.Request]().With("requester").Find(ctx, j.RequestID)
	if err != nil {
		return err
	}
	var actor *models.User
	if j.ActorID != nil {
		if u, err := model.Find[models.User](ctx, *j.ActorID); err == nil {
			actor = &u
		}
	}
	switch req.State {
	case lifecycle.Pending, lifecycle.Failed:
		if err := Move(ctx, &req, lifecycle.Cancelled, actor, "Cancelled before a PR was opened. "+j.Reason, nil); err != nil {
			return err
		}
		Notify(ctx, &req, "cancelled")
		return nil
	case lifecycle.PROpen:
		return cancelPR(ctx, &req, actor, j.Reason)
	case lifecycle.Active:
		return openRemoval(ctx, &req, actor, j.Reason)
	}
	return nil
}

func cancelPR(ctx context.Context, req *models.Request, actor *models.User, reason string) error {
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	comment := "Closed by Tofy: " + strings.TrimSpace(reason)
	if err := git.ClosePR(ctx, req.Repo, *req.PRNumber, comment); err != nil {
		return fail(ctx, req, fmt.Errorf("closing PR #%d: %w", *req.PRNumber, err))
	}
	if err := Move(ctx, req, lifecycle.Cancelled, actor, fmt.Sprintf("Closed PR #%d. %s", *req.PRNumber, reason), nil); err != nil {
		return err
	}
	Notify(ctx, req, "cancelled")
	return nil
}

func openRemoval(ctx context.Context, req *models.Request, actor *models.User, reason string) error {
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	result, err := drift.Check(ctx, req.Tracked(), reader(git, req))
	if err != nil {
		return fail(ctx, req, fmt.Errorf("reading tracked files: %w", err))
	}
	if result.AllMissing() {
		err := Move(ctx, req, lifecycle.Removed, actor, "Every tracked file was already gone from "+req.BaseBranch+": removed externally, no PR opened.", db.Values{
			"removed_externally": true, "drift": &db.JSON[drift.Result]{V: result},
		})
		if err != nil {
			return err
		}
		Notify(ctx, req, "removed_externally")
		return nil
	}

	var changes []gitprovider.Change
	for _, f := range req.Files.V {
		if !slices.Contains(result.Missing, f.Path) {
			changes = append(changes, gitprovider.Change{Path: f.Path, Delete: true})
		}
	}
	branch := fmt.Sprintf("tofy/remove-%d-%s", req.ID, suffix())
	title := "Remove: " + req.Title
	if err := git.CommitFiles(ctx, req.Repo, req.BaseBranch, branch, fmt.Sprintf("%s\n\nTofy request #%d", title, req.ID), changes); err != nil {
		return fail(ctx, req, fmt.Errorf("committing the removal: %w", err))
	}
	pr, err := git.OpenPR(ctx, req.Repo, gitprovider.NewPR{Title: title, Body: removalBody(ctx, req, result, reason), Head: branch, Base: req.BaseBranch})
	if err != nil {
		return fail(ctx, req, fmt.Errorf("opening the removal PR: %w", err))
	}
	values := db.Values{
		"removal_branch": branch, "removal_pr_number": pr.Number, "removal_pr_url": pr.URL,
		"removal_opened_at": clock.Now(ctx), "drift": &db.JSON[drift.Result]{V: result}, "error": nil,
	}
	if len(result.Modified) > 0 {
		values["modified"] = true
	}
	if err := Move(ctx, req, lifecycle.RemovalPROpen, actor, fmt.Sprintf("Opened removal PR #%d. %s", pr.Number, reason), values); err != nil {
		return err
	}
	Notify(ctx, req, "removal_opened")
	return nil
}

func removalBody(ctx context.Context, req *models.Request, result drift.Result, reason string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Removes the files of [Tofy request #%d](%s), requested by %s.\n\n", req.ID, RequestURL(ctx, req.ID), req.Requester.Email)
	if reason = strings.TrimSpace(reason); reason != "" {
		b.WriteString("Reason: " + reason + "\n\n")
	}
	if len(result.Modified) > 0 {
		b.WriteString("> [!WARNING]\n> These files were modified after Tofy created them. They are deleted anyway; check the changes are not needed:\n")
		for _, p := range result.Modified {
			fmt.Fprintf(&b, "> - `%s`\n", p)
		}
		b.WriteString("\n")
	}
	if len(result.Missing) > 0 {
		b.WriteString("Already deleted on the base branch:\n")
		for _, p := range result.Missing {
			fmt.Fprintf(&b, "- `%s`\n", p)
		}
		b.WriteString("\n")
	}
	b.WriteString("Deleted files:\n")
	for _, f := range req.Files.V {
		if !slices.Contains(result.Missing, f.Path) {
			fmt.Fprintf(&b, "- `%s`\n", f.Path)
		}
	}
	return b.String()
}

func reader(git gitprovider.Provider, req *models.Request) drift.Reader {
	return func(ctx context.Context, path string) ([]byte, bool, error) {
		return git.ReadFile(ctx, req.Repo, req.BaseBranch, path)
	}
}

func suffix() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Reconcile re-reads a request's PRs and files from the git host. Webhooks are the
// main signal; this catches anything a missed webhook would leave stale.
type Reconcile struct {
	RequestID int64
}

func (Reconcile) JobName() string { return "tofy.reconcile" }
func (Reconcile) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Backoff: []time.Duration{30 * time.Second}, Timeout: 2 * time.Minute}
}

func (j Reconcile) Handle(ctx context.Context) error {
	req, err := model.Find[models.Request](ctx, j.RequestID)
	if err != nil {
		return err
	}
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	switch req.State {
	case lifecycle.PROpen:
		pr, err := git.GetPR(ctx, req.Repo, *req.PRNumber)
		if err != nil {
			return err
		}
		if !pr.Open {
			return PRClosed(ctx, &req, false, pr.Merged)
		}
	case lifecycle.RemovalPROpen:
		pr, err := git.GetPR(ctx, req.Repo, *req.RemovalPRNumber)
		if err != nil {
			return err
		}
		if !pr.Open {
			return PRClosed(ctx, &req, true, pr.Merged)
		}
		return checkDrift(ctx, &req, git)
	case lifecycle.Active:
		return checkDrift(ctx, &req, git)
	}
	return nil
}

// PRClosed applies a closed creation or removal PR to the request.
func PRClosed(ctx context.Context, req *models.Request, removal, merged bool) error {
	next, err := lifecycle.PRClosed(req.State, removal, merged)
	if err != nil {
		return nil
	}
	var msg, event string
	values := db.Values{}
	switch {
	case !removal && merged:
		msg, event = fmt.Sprintf("PR #%d merged: the request is active.", *req.PRNumber), "applied"
		values["merged_at"] = clock.Now(ctx)
	case !removal:
		msg, event = fmt.Sprintf("PR #%d was closed without merging.", *req.PRNumber), "cancelled"
	case merged:
		msg, event = fmt.Sprintf("Removal PR #%d merged: the files are gone.", *req.RemovalPRNumber), "revoked"
	default:
		msg, event = fmt.Sprintf("Removal PR #%d was closed without merging: the request is active again.", *req.RemovalPRNumber), "removal_closed"
		values["removal_pr_number"], values["removal_pr_url"], values["removal_branch"], values["removal_opened_at"] = nil, nil, nil, nil
	}
	if err := Move(ctx, req, next, nil, msg, values); err != nil {
		return err
	}
	Notify(ctx, req, event)
	if next == lifecycle.Active && req.ExpiresAt != nil && !req.ExpiresAt.After(clock.Now(ctx)) {
		_, err := queue.Dispatch(ctx, Remove{RequestID: req.ID, Reason: "The request expired."})
		return err
	}
	return nil
}

func checkDrift(ctx context.Context, req *models.Request, git gitprovider.Provider) error {
	result, err := drift.Check(ctx, req.Tracked(), reader(git, req))
	if err != nil {
		return err
	}
	values := db.Values{"checked_at": clock.Now(ctx), "drift": &db.JSON[drift.Result]{V: result}}
	newlyModified := result.Drifted() && !req.Modified
	newlyDeleted := result.AllMissing() && !req.DeletedExternally
	if newlyModified {
		values["modified"] = true
	}
	if newlyDeleted {
		values["deleted_externally"] = true
	}
	if err := model.Update(ctx, req, values); err != nil {
		return err
	}
	if newlyModified {
		paths := append(append([]string{}, result.Modified...), result.Missing...)
		_ = Record(ctx, req, nil, models.FlagEvent, "Tracked files changed on "+req.BaseBranch+": "+strings.Join(paths, ", "))
		Notify(ctx, req, "modified")
	}
	if newlyDeleted {
		_ = Record(ctx, req, nil, models.FlagEvent, "Every tracked file was deleted from "+req.BaseBranch+" outside Tofy.")
		Notify(ctx, req, "deleted_externally")
	}
	return nil
}

// HandleWebhook applies a verified webhook from a connection.
func HandleWebhook(ctx context.Context, conn models.GitConnection, ev gitprovider.Event) error {
	switch ev.Kind {
	case gitprovider.PullRequestEvent:
		if !ev.PRClosed {
			return nil
		}
		reqs, err := model.Query[models.Request]().
			WhereEq("connection_id", conn.ID).
			WhereEq("repo", ev.Repo).
			WhereGroup(func(q *model.Builder[models.Request]) *model.Builder[models.Request] {
				return q.WhereEq("pr_number", ev.PRNumber).OrWhereEq("removal_pr_number", ev.PRNumber)
			}).
			Get(ctx)
		if err != nil {
			return err
		}
		for i := range reqs {
			req := &reqs[i]
			removal := req.RemovalPRNumber != nil && *req.RemovalPRNumber == ev.PRNumber && req.State == lifecycle.RemovalPROpen
			if err := PRClosed(ctx, req, removal, ev.PRMerged); err != nil {
				return err
			}
		}
	case gitprovider.PushEvent:
		reqs, err := model.Query[models.Request]().
			WhereEq("connection_id", conn.ID).
			WhereEq("repo", ev.Repo).
			WhereEq("base_branch", ev.Branch).
			WhereIn("state", []lifecycle.State{lifecycle.Active, lifecycle.RemovalPROpen}).
			Get(ctx)
		if err != nil {
			return err
		}
		for _, req := range reqs {
			if touches(req, ev.Paths) {
				if _, err := queue.Dispatch(ctx, Reconcile{RequestID: req.ID}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func touches(req models.Request, paths []string) bool {
	for _, f := range req.Files.V {
		if slices.Contains(paths, f.Path) {
			return true
		}
	}
	return false
}
