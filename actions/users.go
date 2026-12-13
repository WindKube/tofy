package actions

import (
	"cmp"
	"context"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/access"
	"app/clock"
	"app/models"
	"app/oidc"
	"app/services"
)

// SignIn finds or creates the user for an OIDC profile and refreshes their groups.
func SignIn(ctx context.Context, profile *social.Profile) (*models.User, error) {
	settings := services.From(ctx).Auth
	groups := oidc.Groups(profile.Raw, settings.GroupsClaim)
	values := db.Values{
		"email":         profile.Email,
		"name":          cmp.Or(profile.Name, profile.Nickname, profile.Email, profile.ID),
		"groups":        db.JSON[[]string]{V: groups},
		"last_login_at": clock.Now(ctx),
	}
	user, created, err := model.FirstOrCreate[models.User](ctx, db.Values{"sub": profile.ID}, values)
	if err != nil {
		return nil, err
	}
	if !created {
		if err := model.Update(ctx, &user, values); err != nil {
			return nil, err
		}
	}
	return &user, nil
}

func Subject(ctx context.Context, user *models.User) access.Subject {
	if user == nil {
		return access.Subject{}
	}
	return access.New(user.ID, user.Groups.V, services.From(ctx).Auth.AdminGroup)
}
