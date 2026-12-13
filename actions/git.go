package actions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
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
	if req.State != lifecycle.Pending && !orphaned(req) {
		return nil
	}
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	if orphaned(req) {
		return closeOrphan(ctx, git, &req)
	}
	spec := req.Version.Spec.V
	branch, err := stableBranch(ctx, &req, "branch", func(r *models.Request) *string { return r.Branch }, fmt.Sprintf("tofy/request-%d", req.ID))
	if err != nil {
		return err
	}
	exists, err := git.BranchExists(ctx, req.Repo, branch)
	if err != nil {
		return fail(ctx, &req, fmt.Errorf("checking branch %s: %w", branch, err))
	}
	if !exists {
		taken, err := takenPaths(ctx, git, req)
		if err != nil {
			return fail(ctx, &req, fmt.Errorf("checking the target paths: %w", err))
		}
		if taken != "" {
			_ = fail(ctx, &req, errors.New(taken))
			return Move(ctx, &req, lifecycle.Failed, nil, taken, nil)
		}
		changes := make([]gitprovider.Change, len(req.Files.V))
		for i, f := range req.Files.V {
			changes[i] = gitprovider.Change{Path: f.Path, Content: f.Content}
		}
		message := fmt.Sprintf("%s\n\nTofy request #%d by %s", req.Title, req.ID, req.Requester.Email)
		if err := git.CommitFiles(ctx, req.Repo, req.BaseBranch, branch, message, changes); err != nil {
			return fail(ctx, &req, fmt.Errorf("committing files: %w", err))
		}
	}
	pr, err := openOrFind(ctx, git, req.Repo, exists, gitprovider.NewPR{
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
		"pr_number": pr.Number, "pr_url": pr.URL, "error": nil,
	})
	if errors.Is(err, ErrStale) {
		if err := model.Refresh(ctx, &req); err != nil {
			return err
		}
		if orphaned(req) {
			return closeOrphan(ctx, git, &req)
		}
		return nil
	}
	if err != nil {
		return err
	}
	Notify(ctx, &req, "pr_opened")
	return nil
}

// orphaned is a request cancelled while its OpenPR job was committing: the job
// may have opened a PR that nothing tracks.
func orphaned(req models.Request) bool {
	return req.State == lifecycle.Cancelled && req.Branch != nil && req.PRNumber == nil
}

func closeOrphan(ctx context.Context, git gitprovider.Provider, req *models.Request) error {
	pr, open, err := git.FindOpenPR(ctx, req.Repo, req.BaseBranch, *req.Branch)
	if err != nil || !open {
		return err
	}
	if err := git.ClosePR(ctx, req.Repo, pr.Number, "Closed by Tofy: the request was cancelled while this PR was being opened."); err != nil {
		return err
	}
	return Record(ctx, req, nil, models.NoteEvent, fmt.Sprintf("Closed PR #%d: it was opened after the request was cancelled.", pr.Number))
}

// stableBranch returns the branch already recorded in column, or records a new
// one first, so every retry commits to and opens its PR from the same branch.
// The write is conditional: of two jobs racing, both end up with the winner's branch.
func stableBranch(ctx context.Context, req *models.Request, column string, get func(*models.Request) *string, prefix string) (string, error) {
	if current := get(req); current != nil && *current != "" {
		return *current, nil
	}
	branch := prefix + "-" + suffix()
	n, err := model.Query[models.Request]().WhereEq("id", req.ID).WhereNull(column).Update(ctx, db.Values{column: branch})
	if err != nil {
		return "", err
	}
	if err := model.Refresh(ctx, req); err != nil {
		return "", err
	}
	if current := get(req); n == 0 && current != nil {
		return *current, nil
	}
	return branch, nil
}

// openOrFind opens the PR, or picks up the one an earlier attempt opened from
// the same branch before it could record it.
func openOrFind(ctx context.Context, git gitprovider.Provider, repo string, branchExisted bool, pr gitprovider.NewPR) (gitprovider.PR, error) {
	if branchExisted {
		found, ok, err := git.FindOpenPR(ctx, repo, pr.Base, pr.Head)
		if err != nil {
			return gitprovider.PR{}, err
		}
		if ok {
			return found, nil
		}
	}
	return git.OpenPR(ctx, repo, pr)
}

// takenPaths explains why req must not write its files: an older live request on
// the same target holds one of the paths, or a path already exists on the base branch.
func takenPaths(ctx context.Context, git gitprovider.Provider, req models.Request) (string, error) {
	if msg, err := ClaimedPaths(ctx, req); err != nil || msg != "" {
		return msg, err
	}
	var existing []string
	for _, f := range req.Files.V {
		_, found, err := git.ReadFile(ctx, req.Repo, req.BaseBranch, f.Path)
		if err != nil {
			return "", err
		}
		if found {
			existing = append(existing, f.Path)
		}
	}
	if len(existing) > 0 {
		return fmt.Sprintf("These files already exist on %s and Tofy will not overwrite them: %s", req.BaseBranch, strings.Join(existing, ", ")), nil
	}
	return "", nil
}

// ClaimedPaths reports the paths of req that another request on the same
// connection, repository and base branch already holds. Removed, cancelled and
// failed requests hold none: a failed one never got its files merged. A saved
// request only yields to older ones, so of two racing submissions the newer one fails.
func ClaimedPaths(ctx context.Context, req models.Request) (string, error) {
	q := model.Query[models.Request]().
		WhereEq("connection_id", req.ConnectionID).
		WhereEq("repo", req.Repo).
		WhereEq("base_branch", req.BaseBranch).
		WhereNotIn("state", []lifecycle.State{lifecycle.Removed, lifecycle.Cancelled, lifecycle.Failed})
	if req.ID != 0 {
		q = q.WhereLt("id", req.ID)
	}
	others, err := q.OrderBy("id").Get(ctx)
	if err != nil {
		return "", err
	}
	mine := map[string]bool{}
	for _, f := range req.Files.V {
		mine[f.Path] = true
	}
	for _, other := range others {
		var shared []string
		for _, f := range other.Files.V {
			if mine[f.Path] {
				shared = append(shared, f.Path)
			}
		}
		if len(shared) > 0 {
			return fmt.Sprintf("Request #%d already holds these files: %s", other.ID, strings.Join(shared, ", ")), nil
		}
	}
	return "", nil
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
	// Expired is set by the expiry sweep: the job does nothing if the expiry moved since.
	Expired bool
}

func (Remove) JobName() string           { return "tofy.remove" }
func (Remove) JobOptions() queue.Options { return retry }

// Failed lets the sweep or "Remove now" queue the removal again.
func (j Remove) Failed(ctx context.Context, err error) error {
	_, updateErr := model.Query[models.Request]().WhereEq("id", j.RequestID).Update(ctx, db.Values{"removal_queued_at": nil})
	return updateErr
}

func (j Remove) Handle(ctx context.Context) error {
	req, err := model.Query[models.Request]().With("requester").Find(ctx, j.RequestID)
	if err != nil {
		return err
	}
	if j.Expired && (req.ExpiresAt == nil || req.ExpiresAt.After(clock.Now(ctx))) {
		return model.Update(ctx, &req, db.Values{"removal_queued_at": nil})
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
		return openRemoval(ctx, &req, actor, j.Reason, j.Expired)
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

func openRemoval(ctx context.Context, req *models.Request, actor *models.User, reason string, expired bool) error {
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
	branch, err := stableBranch(ctx, req, "removal_branch", func(r *models.Request) *string { return r.RemovalBranch }, fmt.Sprintf("tofy/remove-%d", req.ID))
	if err != nil {
		return err
	}
	exists, err := git.BranchExists(ctx, req.Repo, branch)
	if err != nil {
		return fail(ctx, req, fmt.Errorf("checking branch %s: %w", branch, err))
	}
	title := "Remove: " + req.Title
	if !exists {
		if err := git.CommitFiles(ctx, req.Repo, req.BaseBranch, branch, fmt.Sprintf("%s\n\nTofy request #%d", title, req.ID), changes); err != nil {
			return fail(ctx, req, fmt.Errorf("committing the removal: %w", err))
		}
	}
	pr, err := openOrFind(ctx, git, req.Repo, exists, gitprovider.NewPR{Title: title, Body: removalBody(ctx, req, result, reason), Head: branch, Base: req.BaseBranch})
	if err != nil {
		return fail(ctx, req, fmt.Errorf("opening the removal PR: %w", err))
	}
	values := db.Values{
		"removal_pr_number": pr.Number, "removal_pr_url": pr.URL, "removal_expired": expired,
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
	pr := req.PRNumber
	if removal {
		pr = req.RemovalPRNumber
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
		if req.ExpiresAt != nil && !req.ExpiresAt.After(clock.Now(ctx)) {
			msg += " It is still expired, so Tofy will open a new removal PR; extend the expiry to keep it."
		}
		for k, v := range clearedRemoval {
			values[k] = v
		}
	}
	if err := Move(ctx, req, next, nil, msg, values); err != nil {
		if errors.Is(err, ErrStale) {
			slog.InfoContext(ctx, "PR close already applied", "request", req.ID, "pr", *pr)
			return nil
		}
		return err
	}
	Notify(ctx, req, event)
	return nil
}

var clearedRemoval = db.Values{
	"removal_pr_number": nil, "removal_pr_url": nil, "removal_branch": nil,
	"removal_opened_at": nil, "removal_queued_at": nil, "removal_expired": false,
}

// CancelRemoval closes an open removal PR and returns the request to active,
// after the requester moved the expiry into the future.
type CancelRemoval struct {
	RequestID int64
	ActorID   *int64
}

func (CancelRemoval) JobName() string           { return "tofy.cancel_removal" }
func (CancelRemoval) JobOptions() queue.Options { return retry }

func (j CancelRemoval) Handle(ctx context.Context) error {
	req, err := model.Find[models.Request](ctx, j.RequestID)
	if err != nil {
		return err
	}
	if req.State != lifecycle.RemovalPROpen || req.RemovalPRNumber == nil || !req.RemovalExpired {
		return nil
	}
	if req.ExpiresAt != nil && !req.ExpiresAt.After(clock.Now(ctx)) {
		return nil
	}
	git, _, err := services.From(ctx).Git.Provider(ctx, req.ConnectionID)
	if err != nil {
		return err
	}
	number := *req.RemovalPRNumber
	if err := git.ClosePR(ctx, req.Repo, number, "Closed by Tofy: the request's expiry was extended."); err != nil {
		return fail(ctx, &req, fmt.Errorf("closing removal PR #%d: %w", number, err))
	}
	var actor *models.User
	if j.ActorID != nil {
		if u, err := model.Find[models.User](ctx, *j.ActorID); err == nil {
			actor = &u
		}
	}
	values := db.Values{"error": nil}
	for k, v := range clearedRemoval {
		values[k] = v
	}
	err = Move(ctx, &req, lifecycle.Active, actor, fmt.Sprintf("Closed removal PR #%d: the expiry was extended, the request is active again.", number), values)
	if errors.Is(err, ErrStale) {
		return nil
	}
	if err != nil {
		return err
	}
	Notify(ctx, &req, "removal_closed")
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
