package actions

import (
	"context"
	"time"

	"go.laravel.com/model"

	"app/access"
	"app/lifecycle"
	"app/models"
)

// VisibleRequests scopes requests to what a subject may see: their own, those of
// templates their groups own, or everything for admins.
func VisibleRequests(ctx context.Context, s access.Subject) (*model.Builder[models.Request], error) {
	q := model.Query[models.Request]()
	if s.Admin {
		return q, nil
	}
	owned, err := model.Query[models.Template]().WhereIn("owner_group", s.Groups).Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}
	return q.WhereGroup(func(q *model.Builder[models.Request]) *model.Builder[models.Request] {
		return q.WhereEq("requester_id", s.UserID).OrWhereGroup(func(q *model.Builder[models.Request]) *model.Builder[models.Request] {
			return q.WhereIn("template_id", owned)
		})
	}), nil
}

// RequestView is a request as the UI lists it, with derived flags.
type RequestView struct {
	models.Request
	TemplateName   string `json:"template_name"`
	RequesterEmail string `json:"requester_email"`
	RemovalOverdue bool   `json:"removal_overdue"`
}

func Views(reqs []models.Request, now time.Time) []RequestView {
	out := make([]RequestView, len(reqs))
	for i, r := range reqs {
		v := RequestView{Request: r, RemovalOverdue: lifecycle.RemovalOverdue(r.State, r.RemovalOpenedAt, now)}
		if r.Template != nil {
			v.TemplateName = r.Template.Name
		}
		if r.Requester != nil {
			v.RequesterEmail = r.Requester.Email
		}
		v.Request.Files.V = nil
		out[i] = v
	}
	return out
}
