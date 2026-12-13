package sociallogin

import (
	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/web"

	"app/actions"
)

func Redirect(r *web.Request) *web.Response {
	return social.Redirect(r, social.Provider(r.PathValue("provider")))
}

func Callback(r *web.Request) *web.Response {
	profile, err := social.User(r, social.Provider(r.PathValue("provider")))
	if err != nil {
		return web.Fail(err)
	}
	user, err := actions.SignIn(r, profile)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntendedRoute("dashboard")
}
