package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
)

// User is someone who signed in through OIDC. Groups are refreshed at each login.
type User struct {
	ID            int64             `json:"id"`
	Sub           string            `json:"-"`
	Email         string            `json:"email"`
	Name          string            `json:"name"`
	Groups        db.JSON[[]string] `json:"groups"`
	SlackOptOut   bool              `json:"slack_opt_out" db:",default"`
	RememberToken *string           `json:"-"`
	LastLoginAt   *time.Time        `json:"last_login_at"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return ""
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
