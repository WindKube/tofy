package models

import (
	"time"

	"go.laravel.com/crypt"
)

type Provider string

const (
	GitHubApp   Provider = "github_app"
	GitHubToken Provider = "github_token"
	Forgejo     Provider = "forgejo"
)

// GitConnection is a git host Tofy opens PRs on. Credentials and the webhook secret
// are encrypted with APP_KEY and never leave the server.
type GitConnection struct {
	ID            int64                        `json:"id"`
	Name          string                       `json:"name"`
	Provider      Provider                     `json:"provider"`
	BaseURL       string                       `json:"base_url"`
	APIURL        *string                      `json:"api_url" db:"api_url"`
	AppID         *int64                       `json:"app_id"`
	Credentials   crypt.Encrypted[Credentials] `json:"-"`
	WebhookSecret crypt.Encrypted[string]      `json:"-"`
	CreatedAt     time.Time                    `json:"created_at"`
	UpdatedAt     time.Time                    `json:"updated_at"`
}

type Credentials struct {
	Token      string `json:"token,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
}
