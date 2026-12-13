package requestpreviews

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type previewInput struct {
	Vars map[string]any `json:"vars"`
}

func Store(r *web.Request) *web.Response {
	tmpl, err := model.FromRoute[models.Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if !actions.Subject(r, user).CanRequest(tmpl.OwnerGroup, tmpl.AllowedGroups.V) {
		return web.Abort(http.StatusNotFound)
	}
	in, err := r.Bind[previewInput]()
	if err != nil {
		return web.Fail(err)
	}
	version, err := actions.CurrentVersion(r, tmpl)
	if err != nil {
		return web.Fail(err)
	}
	draft := actions.Prepare(r, tmpl, version, user, in.Vars)
	return web.JSON(map[string]any{"rendered": draft.Rendered, "errors": draft.Errors})
}
