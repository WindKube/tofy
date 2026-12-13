package templates

import (
	"net/http"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/expiry"
	"app/models"
	"app/templating"
)

type listed struct {
	models.Template
	Description string `json:"description"`
	CanRequest  bool   `json:"can_request"`
	CanManage   bool   `json:"can_manage"`
}

func Index(r *web.Request) *web.Response {
	s := actions.Subject(r, models.CurrentUser(r))
	all, err := model.Query[models.Template]().WhereEq("archived", false).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	out := []listed{}
	for _, t := range all {
		item := listed{Template: t, CanRequest: s.CanRequest(t.OwnerGroup, t.AllowedGroups.V), CanManage: s.CanManageTemplate(t.OwnerGroup)}
		if !item.CanRequest && !item.CanManage {
			continue
		}
		if v, err := actions.CurrentVersion(r, t); err == nil {
			item.Description = v.Spec.V.Description
		}
		out = append(out, item)
	}
	return inertia.Render("Templates/Index", inertia.Props{"templates": out, "canCreate": s.CanCreateTemplates()})
}

func Create(r *web.Request) *web.Response {
	if !actions.Subject(r, models.CurrentUser(r)).CanCreateTemplates() {
		return web.Abort(http.StatusForbidden)
	}
	thirty, ninety := 30, 90
	blank := actions.TemplateInput{
		Spec: templating.Spec{
			AllowedGroups: []string{},
			Target:        templating.Target{BaseBranch: "main"},
			PathPattern:   "{{ .Vars.name }}/",
			Files:         []templating.File{{Name: "main.tf", Content: ""}},
			Variables:     []templating.Variable{{Name: "name", Label: "Name", Type: templating.String, Required: true}},
			Expiry:        expiry.Policy{DefaultTTLDays: &thirty, MaxTTLDays: &ninety, Extendable: true},
		},
	}
	return editor(r, nil, blank, nil)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if !actions.Subject(r, user).CanCreateTemplates() {
		return web.Abort(http.StatusForbidden)
	}
	in, err := r.Bind[actions.TemplateInput]()
	if err != nil {
		return web.Fail(err)
	}
	if errs := in.Check(); len(errs) > 0 {
		return web.InvalidErrors(actions.Invalid(errs))
	}
	if exists, err := model.Query[models.Template]().WhereEq("slug", in.Slug).Exists(r); err != nil {
		return web.Fail(err)
	} else if exists {
		return web.InvalidErrors(actions.Invalid(map[string]string{"slug": "That slug is taken."}))
	}
	tmpl, err := actions.SaveTemplate(r, nil, in, user, false)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Template created.")
	return web.RedirectRoute("templates.edit", "template", tmpl.ID)
}

func Edit(r *web.Request) *web.Response {
	tmpl, err := model.FromRoute[models.Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if !actions.Subject(r, models.CurrentUser(r)).CanManageTemplate(tmpl.OwnerGroup) {
		return web.Abort(http.StatusForbidden)
	}
	version, err := actions.CurrentVersion(r, tmpl)
	if err != nil {
		return web.Fail(err)
	}
	in := actions.TemplateInput{Slug: tmpl.Slug, Name: version.Name, OwnerGroup: version.OwnerGroup, Locked: tmpl.Locked, Spec: version.Spec.V}
	return editor(r, &tmpl, in, &version)
}

func Update(r *web.Request) *web.Response {
	tmpl, err := model.FromRoute[models.Template](r, "template")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	s := actions.Subject(r, user)
	if !s.CanManageTemplate(tmpl.OwnerGroup) {
		return web.Abort(http.StatusForbidden)
	}
	in, err := r.Bind[actions.TemplateInput]()
	if err != nil {
		return web.Fail(err)
	}
	in.Slug = tmpl.Slug
	if !s.Admin {
		current, err := actions.CurrentVersion(r, tmpl)
		if err != nil {
			return web.Fail(err)
		}
		in.OwnerGroup = tmpl.OwnerGroup
		in.Spec.Target = current.Spec.V.Target
	}
	if errs := in.Check(); len(errs) > 0 {
		return web.InvalidErrors(actions.Invalid(errs))
	}
	if _, err := actions.SaveTemplate(r, &tmpl, in, user, false); err != nil {
		if err == actions.ErrLocked {
			return web.InvalidErrors(actions.Invalid(map[string]string{"locked": err.Error()}))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved as a new version.")
	return web.RedirectRoute("templates.edit", "template", tmpl.ID)
}

func editor(r *web.Request, tmpl *models.Template, in actions.TemplateInput, version *models.TemplateVersion) *web.Response {
	conns, err := model.Query[models.GitConnection]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	type versionItem struct {
		Version   int       `json:"version"`
		CreatedAt time.Time `json:"created_at"`
	}
	versions := []versionItem{}
	if tmpl != nil {
		all, err := model.Query[models.TemplateVersion]().WhereEq("template_id", tmpl.ID).OrderByDesc("version").Limit(20).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, v := range all {
			versions = append(versions, versionItem{Version: v.Version, CreatedAt: v.CreatedAt})
		}
	}
	return inertia.Render("Templates/Edit", inertia.Props{
		"template":    tmpl,
		"input":       in,
		"connections": conns,
		"versions":    versions,
		"isAdmin":     actions.Subject(r, models.CurrentUser(r)).Admin,
	})
}
