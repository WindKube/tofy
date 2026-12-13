package templateimports

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type importInput struct {
	YAML string `json:"yaml"`
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !actions.Subject(r, user).CanCreateTemplates() {
		return web.Abort(http.StatusForbidden)
	}
	in, err := r.Bind[importInput]()
	if err != nil {
		return web.Fail(err)
	}
	tmpl, errs, err := actions.ImportYAML(r, []byte(in.YAML), user)
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return web.InvalidErrors(actions.Invalid(errs))
	}
	inertia.Flash(r, "toast", "Imported "+tmpl.Slug+".")
	return web.RedirectRoute("templates.edit", "template", tmpl.ID)
}
