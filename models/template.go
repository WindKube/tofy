package models

import (
	"time"

	"go.laravel.com/db"

	"app/templating"
)

type Template struct {
	ID             int64             `json:"id"`
	Slug           string            `json:"slug"`
	Name           string            `json:"name"`
	OwnerGroup     string            `json:"owner_group"`
	AllowedGroups  db.JSON[[]string] `json:"allowed_groups"`
	CurrentVersion int               `json:"current_version" db:",default"`
	Locked         bool              `json:"locked" db:",default"`
	Archived       bool              `json:"archived" db:",default"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// TemplateVersion is immutable: every save of a template writes a new one.
type TemplateVersion struct {
	ID         int64                    `json:"id"`
	TemplateID int64                    `json:"template_id"`
	Version    int                      `json:"version"`
	Name       string                   `json:"name"`
	OwnerGroup string                   `json:"owner_group"`
	Spec       db.JSON[templating.Spec] `json:"spec"`
	CreatedBy  *int64                   `json:"created_by"`
	CreatedAt  time.Time                `json:"created_at"`
	UpdatedAt  time.Time                `json:"updated_at"`
}
