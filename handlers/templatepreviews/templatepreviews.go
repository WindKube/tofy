package templatepreviews

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/clock"
	"app/models"
	"app/templating"
)

type previewInput struct {
	Spec templating.Spec `json:"spec"`
	Name string          `json:"name"`
	Vars map[string]any  `json:"vars"`
	// TemplateID is set when previewing edits to an existing template.
	TemplateID *int64 `json:"template_id"`
}

// Store renders an unsaved template with sample values for the editor's preview.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	in, err := r.Bind[previewInput]()
	if err != nil {
		return web.Fail(err)
	}
	subject := actions.Subject(r, user)
	if in.TemplateID == nil {
		if !subject.CanCreateTemplates() {
			return web.Abort(http.StatusForbidden)
		}
	} else {
		tmpl, err := model.Find[models.Template](r, *in.TemplateID)
		if err != nil {
			return web.Abort(http.StatusNotFound)
		}
		if !subject.CanManageTemplate(tmpl.OwnerGroup) {
			return web.Abort(http.StatusForbidden)
		}
	}
	vars, errs := templating.Values(in.Spec.Variables, in.Vars)
	data := templating.Data{
		Vars:     vars,
		Request:  templating.RequestData{ID: 0, RequesterEmail: user.Email, RequesterName: user.Name},
		Template: templating.TemplateData{Name: in.Name},
	}
	out, renderErr := templating.Render(in.Spec, data, clock.Now(r))
	res := map[string]any{"rendered": out, "errors": errs, "error": nil}
	if renderErr != nil {
		res["error"] = renderErr.Error()
	}
	return web.JSON(res)
}
