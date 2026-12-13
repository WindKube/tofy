package templateexports

import (
	"bytes"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

func Show(r *web.Request) *web.Response {
	tmpl, err := model.FromRoute[models.Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if !actions.Subject(r, models.CurrentUser(r)).CanManageTemplate(tmpl.OwnerGroup) {
		return web.Abort(http.StatusForbidden)
	}
	data, err := actions.ExportYAML(r, tmpl)
	if err != nil {
		return web.Fail(err)
	}
	return web.Attachment(tmpl.Slug+".yaml", bytes.NewReader(data))
}
