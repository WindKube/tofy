package webhooks

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/connections"
	"app/gitprovider"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	conn, err := model.FromRoute[models.GitConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 25<<20))
	if err != nil {
		return web.Fail(err)
	}
	ev, err := connections.ParserFor(conn.Provider).ParseWebhook(r.Header, body, conn.WebhookSecret.Value)
	if errors.Is(err, gitprovider.ErrSignature) {
		slog.WarnContext(r, "rejected a webhook", "connection", conn.Name, "error", err)
		return web.Abort(http.StatusUnauthorized)
	}
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if err := actions.HandleWebhook(r, conn, ev); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
