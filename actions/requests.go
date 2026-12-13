package actions

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/clock"
	"app/expiry"
	"app/lifecycle"
	"app/models"
	"app/templating"
)

// Draft is a request before it is saved: what the form sent, validated and rendered.
type Draft struct {
	Vars     map[string]any
	Rendered templating.Rendered
	Errors   map[string]string
}

func renderData(tmpl models.Template, version models.TemplateVersion, user *models.User, vars map[string]any, id int64) templating.Data {
	return templating.Data{
		Vars:     vars,
		Request:  templating.RequestData{ID: id, RequesterEmail: user.Email, RequesterName: user.Name},
		Template: templating.TemplateData{Name: version.Name, Slug: tmpl.Slug, Version: version.Version},
	}
}

// Prepare validates form values against the version's variables and renders a preview.
func Prepare(ctx context.Context, tmpl models.Template, version models.TemplateVersion, user *models.User, input map[string]any) Draft {
	vars, errs := templating.Values(version.Spec.V.Variables, input)
	d := Draft{Vars: vars, Errors: map[string]string{}}
	for k, v := range errs {
		d.Errors["vars."+k] = v
	}
	if len(d.Errors) > 0 {
		return d
	}
	rendered, err := templating.Render(version.Spec.V, renderData(tmpl, version, user, vars, 0), clock.Now(ctx))
	if err != nil {
		d.Errors["render"] = err.Error()
	}
	d.Rendered = rendered
	return d
}

// Submit saves the request and queues the job that opens its PR.
func Submit(ctx context.Context, tmpl models.Template, version models.TemplateVersion, user *models.User, input map[string]any, ttlDays *int) (*models.Request, map[string]string, error) {
	draft := Prepare(ctx, tmpl, version, user, input)
	now := clock.Now(ctx)
	if err := version.Spec.V.Expiry.CheckInitial(now, now, ttlDays); err != nil {
		draft.Errors["ttl_days"] = err.Error()
	}
	if len(draft.Errors) > 0 {
		return nil, draft.Errors, nil
	}

	spec := version.Spec.V
	req := models.Request{
		TemplateID:        tmpl.ID,
		TemplateVersionID: version.ID,
		RequesterID:       user.ID,
		Title:             draft.Rendered.Title,
		State:             lifecycle.Pending,
		Vars:              db.JSON[map[string]any]{V: draft.Vars},
		BasePath:          draft.Rendered.BasePath,
		Files:             db.JSON[[]models.RequestFile]{V: models.FilesFrom(draft.Rendered.Files)},
		Repo:              spec.Target.Repo,
		BaseBranch:        spec.Target.BaseBranch,
		ConnectionID:      spec.Target.ConnectionID,
		ExpiresAt:         expiry.ExpiresAt(now, ttlDays),
	}
	if msg, err := ClaimedPaths(ctx, req); err != nil {
		return nil, nil, err
	} else if msg != "" {
		return nil, map[string]string{"render": msg}, nil
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &req); err != nil {
			return err
		}
		// Placeholders may use .Request.ID, which only exists once the row does.
		final, err := templating.Render(spec, renderData(tmpl, version, user, draft.Vars, req.ID), now)
		if err != nil {
			return err
		}
		values := db.Values{"title": final.Title, "base_path": final.BasePath, "files": db.JSON[[]models.RequestFile]{V: models.FilesFrom(final.Files)}}
		if err := model.Update(ctx, &req, values); err != nil {
			return err
		}
		if err := Record(ctx, &req, user, models.NoteEvent, fmt.Sprintf("Requested from %s v%d.", version.Name, version.Version)); err != nil {
			return err
		}
		_, err = queue.Dispatch(ctx, OpenPR{RequestID: req.ID})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return &req, nil, nil
}

// ChangeExpiry moves a request's expiry within its template version's policy. A
// new expiry in the future also withdraws a removal PR that expiry opened; one
// opened by "Remove now" stays.
func ChangeExpiry(ctx context.Context, req *models.Request, actor *models.User, ttlDays *int) error {
	version, err := model.Find[models.TemplateVersion](ctx, req.TemplateVersionID)
	if err != nil {
		return err
	}
	if req.State.Terminal() {
		return fmt.Errorf("the expiry of a %s request cannot change", req.State)
	}
	if err := version.Spec.V.Expiry.CheckChange(req.CreatedAt, clock.Now(ctx), req.ExpiresAt, ttlDays); err != nil {
		return err
	}
	next := expiry.ExpiresAt(req.CreatedAt, ttlDays)
	values := db.Values{"expires_at": next, "reminded_7d_at": nil, "reminded_1d_at": nil}
	withdraw := req.State == lifecycle.RemovalPROpen && req.RemovalExpired
	msg := "Expiry removed: the request no longer expires."
	if next != nil {
		msg = "Expiry set to " + next.UTC().Format("2006-01-02 15:04 MST") + "."
	}
	if withdraw {
		msg += " Tofy will close the removal PR it opened on expiry."
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, req, values); err != nil {
			return err
		}
		if err := Record(ctx, req, actor, models.NoteEvent, msg); err != nil {
			return err
		}
		if !withdraw {
			return nil
		}
		_, err := queue.Dispatch(ctx, CancelRemoval{RequestID: req.ID, ActorID: actorID(actor)})
		return err
	})
}
