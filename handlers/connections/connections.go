package connections

import (
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type item struct {
	models.GitConnection
	HasToken         bool   `json:"has_token"`
	HasPrivateKey    bool   `json:"has_private_key"`
	HasWebhookSecret bool   `json:"has_webhook_secret"`
	WebhookPath      string `json:"webhook_path"`
}

func Index(r *web.Request) *web.Response {
	if resp := admin(r); resp != nil {
		return resp
	}
	conns, err := model.Query[models.GitConnection]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]item, len(conns))
	for i, c := range conns {
		out[i] = item{
			GitConnection:    c,
			HasToken:         c.Credentials.Value.Token != "",
			HasPrivateKey:    c.Credentials.Value.PrivateKey != "",
			HasWebhookSecret: c.WebhookSecret.Value != "",
			WebhookPath:      fmt.Sprintf("/webhooks/%d", c.ID),
		}
	}
	return inertia.Render("Admin/Connections", inertia.Props{"connections": out})
}

// Form fields left empty on update keep the stored secret.
type Form struct {
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	BaseURL       string `json:"base_url"`
	APIURL        string `json:"api_url"`
	AppID         *int64 `json:"app_id"`
	Token         string `json:"token"`
	PrivateKey    string `json:"private_key"`
	WebhookSecret string `json:"webhook_secret"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Provider, rule.Required, rule.In(string(models.Forgejo), string(models.GitHubApp), string(models.GitHubToken))),
		rule.Field(&f.BaseURL, rule.Required, rule.URL),
	)
}

func Store(r *web.Request) *web.Response {
	if resp := admin(r); resp != nil {
		return resp
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if exists, _ := model.Query[models.GitConnection]().WhereEq("name", form.Name).Exists(r); exists {
		return web.InvalidErrors(actions.Invalid(map[string]string{"name": "That name is taken."}))
	}
	if _, _, err := model.FirstOrCreate[models.GitConnection](r, db.Values{"name": strings.TrimSpace(form.Name)}, values(form, models.GitConnection{})); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Connection saved.")
	return web.RedirectRoute("connections.index")
}

func Update(r *web.Request) *web.Response {
	if resp := admin(r); resp != nil {
		return resp
	}
	conn, err := model.FromRoute[models.GitConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &conn, values(form, conn)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Connection saved.")
	return web.RedirectRoute("connections.index")
}

func Destroy(r *web.Request) *web.Response {
	if resp := admin(r); resp != nil {
		return resp
	}
	conn, err := model.FromRoute[models.GitConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if used, _ := model.Query[models.Request]().WhereEq("connection_id", conn.ID).Exists(r); used {
		return web.InvalidErrors(actions.Invalid(map[string]string{"name": "Requests still use this connection."}))
	}
	if err := model.Delete(r, &conn); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("connections.index")
}

func values(f Form, existing models.GitConnection) db.Values {
	creds := existing.Credentials.Value
	if f.Token != "" {
		creds.Token = f.Token
	}
	if f.PrivateKey != "" {
		creds.PrivateKey = f.PrivateKey
	}
	secret := existing.WebhookSecret.Value
	if f.WebhookSecret != "" {
		secret = f.WebhookSecret
	}
	var api *string
	if f.APIURL != "" {
		api = &f.APIURL
	}
	return db.Values{
		"name":           strings.TrimSpace(f.Name),
		"provider":       models.Provider(f.Provider),
		"base_url":       strings.TrimRight(f.BaseURL, "/"),
		"api_url":        api,
		"app_id":         f.AppID,
		"credentials":    crypt.NewEncrypted(creds),
		"webhook_secret": crypt.NewEncrypted(secret),
	}
}

func admin(r *web.Request) *web.Response {
	if !actions.Subject(r, models.CurrentUser(r)).CanManageSettings() {
		return web.Abort(http.StatusForbidden)
	}
	return nil
}
