package requests

import (
	"net/http"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/clock"
	"app/expiry"
	"app/lifecycle"
	"app/models"
)

type filters struct {
	State string `json:"state"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	q, err := actions.VisibleRequests(r, actions.Subject(r, models.CurrentUser(r)))
	if err != nil {
		return web.Fail(err)
	}
	if f.State != "" {
		q = q.WhereEq("state", f.State)
	}
	reqs, err := q.With("template", "requester").Latest("created_at").OrderByDesc("id").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Requests/Index", inertia.Props{"requests": actions.Views(reqs, clock.Now(r)), "filters": f})
}

func Create(r *web.Request) *web.Response {
	tmpl, version, resp := requestable(r)
	if resp != nil {
		return resp
	}
	spec := version.Spec.V
	return inertia.Render("Requests/Create", inertia.Props{
		"template": map[string]any{
			"id": tmpl.ID, "slug": tmpl.Slug, "name": version.Name, "version": version.Version,
			"description": spec.Description, "repo": spec.Target.Repo, "base_branch": spec.Target.BaseBranch,
			"path_pattern": spec.PathPattern,
		},
		"variables": spec.Variables,
		"policy":    spec.Expiry,
		"now":       clock.Now(r),
	})
}

type newRequest struct {
	Vars    map[string]any `json:"vars"`
	TTLDays *int           `json:"ttl_days"`
}

func Store(r *web.Request) *web.Response {
	tmpl, version, resp := requestable(r)
	if resp != nil {
		return resp
	}
	in, err := r.Bind[newRequest]()
	if err != nil {
		return web.Fail(err)
	}
	req, errs, err := actions.Submit(r, tmpl, version, models.CurrentUser(r), in.Vars, in.TTLDays)
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return web.InvalidErrors(actions.Invalid(errs))
	}
	inertia.Flash(r, "toast", "Request submitted: Tofy is opening the pull request.")
	return web.RedirectRoute("requests.show", "request", req.ID)
}

func Show(r *web.Request) *web.Response {
	req, resp := Find(r)
	if resp != nil {
		return resp
	}
	events, err := model.Query[models.RequestEvent]().With("actor").WhereEq("request_id", req.ID).OrderBy("created_at").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	now := clock.Now(r)
	policy := req.Version.Spec.V.Expiry
	var ttl *int
	if req.ExpiresAt != nil {
		days := int(req.ExpiresAt.Sub(req.CreatedAt).Round(time.Hour) / expiry.Day)
		ttl = &days
	}
	view := actions.Views([]models.Request{req}, now)[0]
	view.Files = req.Files
	return inertia.Render("Requests/Show", inertia.Props{
		"request":         view,
		"events":          events,
		"policy":          policy,
		"ttlDays":         ttl,
		"latest":          policy.Latest(req.CreatedAt),
		"canRemove":       req.State == lifecycle.Pending || req.State == lifecycle.PROpen || req.State == lifecycle.Active || req.State == lifecycle.Failed,
		"canChangeExpiry": req.State == lifecycle.Pending || req.State == lifecycle.PROpen || req.State == lifecycle.Active,
		"now":             now,
	})
}

// Find loads the route's request with its template, and enforces who may see it.
func Find(r *web.Request) (models.Request, *web.Response) {
	req, err := model.FromRoute[models.Request](r, "request")
	if err != nil {
		return req, web.Fail(err)
	}
	if err := model.Load(r, &req, "template", "requester", "version"); err != nil {
		return req, web.Fail(err)
	}
	if !actions.Subject(r, models.CurrentUser(r)).CanActOnRequest(req.RequesterID, req.Template.OwnerGroup) {
		return req, web.Abort(http.StatusNotFound)
	}
	return req, nil
}

func requestable(r *web.Request) (models.Template, models.TemplateVersion, *web.Response) {
	tmpl, err := model.FromRoute[models.Template](r, "template")
	if err != nil {
		return tmpl, models.TemplateVersion{}, web.Fail(err)
	}
	if tmpl.Archived || !actions.Subject(r, models.CurrentUser(r)).CanRequest(tmpl.OwnerGroup, tmpl.AllowedGroups.V) {
		return tmpl, models.TemplateVersion{}, web.Abort(http.StatusNotFound)
	}
	version, err := actions.CurrentVersion(r, tmpl)
	if err != nil {
		return tmpl, version, web.Fail(err)
	}
	return tmpl, version, nil
}
