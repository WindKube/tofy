// Package connections turns stored git connections into gitprovider clients.
package connections

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/model"

	"app/gitprovider"
	"app/gitprovider/forgejo"
	"app/gitprovider/github"
	"app/models"
)

// Registry caches one client per connection, so a GitHub App's installation
// tokens are reused until they expire.
type Registry struct {
	// Override, when set, replaces every provider. Tests use it to fake the git host.
	Override gitprovider.Provider

	mu    sync.Mutex
	cache map[int64]cached
}

type cached struct {
	updated  time.Time
	provider gitprovider.Provider
}

func NewRegistry() *Registry {
	return &Registry{cache: map[int64]cached{}}
}

func (r *Registry) Provider(ctx context.Context, id int64) (gitprovider.Provider, models.GitConnection, error) {
	conn, err := model.Find[models.GitConnection](ctx, id)
	if err != nil {
		return nil, conn, fmt.Errorf("loading git connection %d: %w", id, err)
	}
	if r.Override != nil {
		return r.Override, conn, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.cache[id]; ok && c.updated.Equal(conn.UpdatedAt) {
		return c.provider, conn, nil
	}
	p, err := Build(conn)
	if err != nil {
		return nil, conn, err
	}
	r.cache[id] = cached{updated: conn.UpdatedAt, provider: p}
	return p, conn, nil
}

func Build(conn models.GitConnection) (gitprovider.Provider, error) {
	creds := conn.Credentials.Value
	api := ""
	if conn.APIURL != nil {
		api = *conn.APIURL
	}
	switch conn.Provider {
	case models.Forgejo:
		return forgejo.New(conn.BaseURL, creds.Token), nil
	case models.GitHubToken:
		return github.NewToken(api, creds.Token), nil
	case models.GitHubApp:
		if conn.AppID == nil {
			return nil, fmt.Errorf("connection %s: a GitHub App needs an app ID", conn.Name)
		}
		return github.NewApp(api, *conn.AppID, creds.PrivateKey)
	}
	return nil, fmt.Errorf("connection %s: unknown provider %q", conn.Name, conn.Provider)
}

// ParserFor returns a webhook parser for a provider kind without credentials.
func ParserFor(p models.Provider) gitprovider.Provider {
	if p == models.Forgejo {
		return forgejo.New("", "")
	}
	return github.NewToken("", "")
}
