package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"sigs.k8s.io/yaml"

	"app/models"
	"app/templating"
)

var ErrLocked = errors.New("this template is managed as code (IaC lock): import a YAML file to change it")

// TemplateInput is the editable part of a template; each save becomes a new version.
type TemplateInput struct {
	Slug       string          `json:"slug"`
	Name       string          `json:"name"`
	OwnerGroup string          `json:"owner_group"`
	Locked     bool            `json:"locked"`
	Spec       templating.Spec `json:"spec"`
}

// Check reports form errors keyed by field.
func (in *TemplateInput) Check() map[string]string {
	in.Slug = templating.Slug(in.Slug)
	in.Name = strings.TrimSpace(in.Name)
	in.OwnerGroup = strings.TrimSpace(in.OwnerGroup)
	errs := in.Spec.Check()
	if in.Slug == "" {
		errs["slug"] = "The slug is required."
	}
	if in.Name == "" {
		errs["name"] = "The name is required."
	}
	if in.OwnerGroup == "" {
		errs["owner_group"] = "The owner group is required."
	}
	return errs
}

// SaveTemplate creates a template, or adds a version to tmpl when it is not nil.
// fromCode is true for YAML imports, which may change locked templates.
func SaveTemplate(ctx context.Context, tmpl *models.Template, in TemplateInput, actor *models.User, fromCode bool) (*models.Template, error) {
	if tmpl != nil && tmpl.Locked && !fromCode {
		return nil, ErrLocked
	}
	if _, err := model.Find[models.GitConnection](ctx, in.Spec.Target.ConnectionID); err != nil {
		return nil, fmt.Errorf("git connection %d: %w", in.Spec.Target.ConnectionID, err)
	}
	if in.Spec.AllowedGroups == nil {
		in.Spec.AllowedGroups = []string{}
	}
	if tmpl != nil {
		unchanged, err := sameAsCurrent(ctx, *tmpl, in)
		if err != nil {
			return nil, err
		}
		if unchanged {
			if tmpl.Locked != in.Locked {
				if err := model.Update(ctx, tmpl, db.Values{"locked": in.Locked}); err != nil {
					return nil, err
				}
			}
			return tmpl, nil
		}
	}
	var saved models.Template
	err := db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{
			"name":           in.Name,
			"owner_group":    in.OwnerGroup,
			"allowed_groups": db.JSON[[]string]{V: in.Spec.AllowedGroups},
			"locked":         in.Locked,
		}
		if tmpl == nil {
			saved = models.Template{Slug: in.Slug, Name: in.Name, OwnerGroup: in.OwnerGroup, AllowedGroups: db.JSON[[]string]{V: in.Spec.AllowedGroups}, Locked: in.Locked}
			if err := model.Create(ctx, &saved); err != nil {
				return err
			}
		} else {
			saved = *tmpl
		}
		values["current_version"] = saved.CurrentVersion + 1
		if err := model.Update(ctx, &saved, values); err != nil {
			return err
		}
		version := models.TemplateVersion{
			TemplateID: saved.ID,
			Version:    saved.CurrentVersion,
			Name:       in.Name,
			OwnerGroup: in.OwnerGroup,
			Spec:       db.JSON[templating.Spec]{V: in.Spec},
			CreatedBy:  actorID(actor),
		}
		return model.Create(ctx, &version)
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// sameAsCurrent keeps re-imports of an unchanged file from minting new versions.
func sameAsCurrent(ctx context.Context, tmpl models.Template, in TemplateInput) (bool, error) {
	current, err := CurrentVersion(ctx, tmpl)
	if err != nil {
		return false, err
	}
	if current.Name != in.Name || current.OwnerGroup != in.OwnerGroup {
		return false, nil
	}
	a, err := json.Marshal(current.Spec.V)
	if err != nil {
		return false, err
	}
	b, err := json.Marshal(in.Spec)
	if err != nil {
		return false, err
	}
	return bytes.Equal(a, b), nil
}

func CurrentVersion(ctx context.Context, tmpl models.Template) (models.TemplateVersion, error) {
	return model.Query[models.TemplateVersion]().WhereEq("template_id", tmpl.ID).WhereEq("version", tmpl.CurrentVersion).First(ctx)
}

// TemplateDocument is the YAML form of a template. The connection is named, not
// numbered, so a file works across Tofy installations.
type TemplateDocument struct {
	Slug       string          `json:"slug"`
	Name       string          `json:"name"`
	OwnerGroup string          `json:"owner_group"`
	Locked     bool            `json:"locked"`
	Connection string          `json:"connection"`
	Spec       templating.Spec `json:"spec"`
}

func ExportYAML(ctx context.Context, tmpl models.Template) ([]byte, error) {
	version, err := CurrentVersion(ctx, tmpl)
	if err != nil {
		return nil, err
	}
	conn, err := model.Find[models.GitConnection](ctx, version.Spec.V.Target.ConnectionID)
	if err != nil {
		return nil, err
	}
	spec := version.Spec.V
	spec.Target.ConnectionID = 0
	return yaml.Marshal(TemplateDocument{Slug: tmpl.Slug, Name: version.Name, OwnerGroup: version.OwnerGroup, Locked: tmpl.Locked, Connection: conn.Name, Spec: spec})
}

// ImportYAML creates or updates the template the document names by slug.
func ImportYAML(ctx context.Context, data []byte, actor *models.User) (*models.Template, map[string]string, error) {
	var doc TemplateDocument
	if err := yaml.UnmarshalStrict(data, &doc); err != nil {
		return nil, map[string]string{"yaml": err.Error()}, nil
	}
	conn, err := model.Query[models.GitConnection]().WhereEq("name", doc.Connection).First(ctx)
	if err != nil {
		return nil, map[string]string{"yaml": fmt.Sprintf("no git connection named %q", doc.Connection)}, nil
	}
	doc.Spec.Target.ConnectionID = conn.ID
	in := TemplateInput{Slug: doc.Slug, Name: doc.Name, OwnerGroup: doc.OwnerGroup, Locked: doc.Locked, Spec: doc.Spec}
	if errs := in.Check(); len(errs) > 0 {
		return nil, errs, nil
	}
	var existing *models.Template
	if found, err := model.Query[models.Template]().WhereEq("slug", in.Slug).First(ctx); err == nil {
		existing = &found
	} else if !db.IsNotFound(err) {
		return nil, nil, err
	}
	saved, err := SaveTemplate(ctx, existing, in, actor, true)
	return saved, nil, err
}
