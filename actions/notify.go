package actions

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/notify"
	"app/services"
)

var eventText = map[string]string{
	"pr_opened":          "opened a pull request for",
	"applied":            "applied (PR merged)",
	"cancelled":          "cancelled (PR closed)",
	"removal_opened":     "opened a removal pull request for",
	"revoked":            "revoked (removal PR merged)",
	"removal_closed":     "closed the removal PR without merging for",
	"removed_externally": "found every file already deleted for",
	"modified":           "detected changed files for",
	"deleted_externally": "detected that every file was deleted for",
	"reminder_7d":        "reminds you: 7 days until expiry of",
	"reminder_1d":        "reminds you: 1 day until expiry of",
}

// Notify queues one delivery per target (the requester's DM and the template's
// channel). A failing delivery is retried by its own job and never blocks the caller.
func Notify(ctx context.Context, req *models.Request, event string) {
	if !services.From(ctx).Notifier.Enabled() {
		return
	}
	for _, target := range []string{"dm", "channel"} {
		if _, err := queue.Dispatch(ctx, SendNotification{RequestID: req.ID, Event: event, Target: target}); err != nil {
			slog.WarnContext(ctx, "queueing a notification failed", "request", req.ID, "event", event, "error", err)
		}
	}
}

type SendNotification struct {
	RequestID int64
	Event     string
	Target    string
}

func (SendNotification) JobName() string { return "tofy.notify" }
func (SendNotification) JobOptions() queue.Options {
	return queue.Options{Tries: 5, Backoff: []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute}, Timeout: 30 * time.Second}
}

func (j SendNotification) Handle(ctx context.Context) error {
	req, err := model.Query[models.Request]().With("requester", "version").Find(ctx, j.RequestID)
	if err != nil {
		return err
	}
	msg := notify.Message{Text: NotificationText(ctx, req, j.Event)}
	switch j.Target {
	case "dm":
		if req.Requester.SlackOptOut {
			return nil
		}
		msg.Email = req.Requester.Email
	case "channel":
		msg.Channel = req.Version.Spec.V.SlackChannel
		if msg.Channel == "" {
			return nil
		}
	}
	for _, d := range services.From(ctx).Notifier.Send(ctx, msg) {
		if d.Err != nil {
			return fmt.Errorf("slack %s: %w", d.Target, d.Err)
		}
		_ = Record(ctx, &req, nil, models.Notification, fmt.Sprintf("Slack %s: %s", d.Target, j.Event))
	}
	return nil
}

func (j SendNotification) Failed(ctx context.Context, err error) error {
	if req, findErr := model.Find[models.Request](ctx, j.RequestID); findErr == nil {
		return Record(ctx, &req, nil, models.Notification, fmt.Sprintf("Slack %s for %s failed: %v", j.Target, j.Event, err))
	}
	return nil
}

// slackEscape keeps a title that requesters shape through variables from
// pinging @channel or posting disguised links.
var slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func NotificationText(ctx context.Context, req models.Request, event string) string {
	text := fmt.Sprintf("Tofy %s request #%d \"%s\": <%s|open in Tofy>", eventText[event], req.ID, slackEscape.Replace(req.Title), RequestURL(ctx, req.ID))
	pr := req.PRURL
	if req.RemovalPRURL != nil {
		pr = req.RemovalPRURL
	}
	if pr != nil {
		text += fmt.Sprintf(" · <%s|pull request>", *pr)
	}
	return text
}
