// Package github talks to GitHub (or GitHub Enterprise) as a GitHub App, or with a
// personal access token for local development.
package github

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"app/gitprovider"
)

type Provider struct {
	api *gitprovider.Client

	appID int64
	key   *rsa.PrivateKey
	pat   string

	mu     sync.Mutex
	tokens map[string]installToken
}

type installToken struct {
	token   string
	expires time.Time
}

// NewApp authenticates as a GitHub App installation on each repository's owner.
func NewApp(apiURL string, appID int64, privateKeyPEM string) (*Provider, error) {
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(privateKeyPEM))
	if err != nil {
		return nil, fmt.Errorf("github: parsing app private key: %w", err)
	}
	p := &Provider{appID: appID, key: key, tokens: map[string]installToken{}}
	p.api = p.client(apiURL)
	return p, nil
}

// NewToken authenticates with a personal access token.
func NewToken(apiURL, token string) *Provider {
	p := &Provider{pat: token}
	p.api = p.client(apiURL)
	return p
}

func (p *Provider) client(apiURL string) *gitprovider.Client {
	if apiURL == "" {
		apiURL = "https://api.github.com"
	}
	return &gitprovider.Client{
		BaseURL: apiURL,
		Accept:  "application/vnd.github+json",
		Auth: func(ctx context.Context, req *http.Request) error {
			req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
			token, err := p.tokenFor(ctx, req.URL.Path)
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+token)
			return nil
		},
	}
}

func (p *Provider) tokenFor(ctx context.Context, path string) (string, error) {
	if p.key == nil {
		if p.pat == "" {
			return "", fmt.Errorf("github: no token configured")
		}
		return p.pat, nil
	}
	if strings.Contains(path, "/app/") || strings.HasSuffix(path, "/installation") {
		return p.appJWT()
	}
	owner, repo, ok := repoOf(path)
	if !ok {
		return p.appJWT()
	}
	p.mu.Lock()
	cached, hit := p.tokens[owner]
	p.mu.Unlock()
	if hit && time.Until(cached.expires) > time.Minute {
		return cached.token, nil
	}
	var inst struct {
		ID int64 `json:"id"`
	}
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+owner+"/"+repo+"/installation", nil, &inst); err != nil {
		return "", fmt.Errorf("github: finding the app installation for %s/%s: %w", owner, repo, err)
	}
	var tok struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := p.api.Do(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", inst.ID), nil, &tok); err != nil {
		return "", fmt.Errorf("github: creating an installation token: %w", err)
	}
	p.mu.Lock()
	p.tokens[owner] = installToken{token: tok.Token, expires: tok.ExpiresAt}
	p.mu.Unlock()
	return tok.Token, nil
}

func (p *Provider) appJWT() (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
		Issuer:    fmt.Sprint(p.appID),
	}
	return jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(p.key)
}

func repoOf(path string) (string, string, bool) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "repos" {
			return parts[i+1], parts[i+2], true
		}
	}
	return "", "", false
}

func (p *Provider) CommitFiles(ctx context.Context, repo, base, branch, message string, changes []gitprovider.Change) error {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/git/ref/heads/"+base, nil, &ref); err != nil {
		return err
	}
	var parent struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/git/commits/"+ref.Object.SHA, nil, &parent); err != nil {
		return err
	}
	entries := make([]map[string]any, 0, len(changes))
	for _, c := range changes {
		entry := map[string]any{"path": c.Path, "mode": "100644", "type": "blob"}
		if c.Delete {
			entry["sha"] = nil
		} else {
			entry["content"] = c.Content
		}
		entries = append(entries, entry)
	}
	var tree struct {
		SHA string `json:"sha"`
	}
	if err := p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/git/trees", map[string]any{"base_tree": parent.Tree.SHA, "tree": entries}, &tree); err != nil {
		return err
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	body := map[string]any{"message": message, "tree": tree.SHA, "parents": []string{ref.Object.SHA}}
	if err := p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/git/commits", body, &commit); err != nil {
		return err
	}
	return p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": commit.SHA}, nil)
}

func (p *Provider) BranchExists(ctx context.Context, repo, branch string) (bool, error) {
	err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/git/ref/heads/"+branch, nil, nil)
	if gitprovider.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

type pull struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
	State   string `json:"state"`
	Merged  bool   `json:"merged"`
}

func (pl pull) pr() gitprovider.PR {
	return gitprovider.PR{Number: pl.Number, URL: pl.HTMLURL, Open: pl.State == "open", Merged: pl.Merged}
}

func (p *Provider) OpenPR(ctx context.Context, repo string, pr gitprovider.NewPR) (gitprovider.PR, error) {
	var created pull
	body := map[string]any{"title": pr.Title, "body": pr.Body, "head": pr.Head, "base": pr.Base}
	if err := p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/pulls", body, &created); err != nil {
		return gitprovider.PR{}, err
	}
	if len(pr.Labels) > 0 {
		_ = p.api.Do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/labels", repo, created.Number), map[string]any{"labels": pr.Labels}, nil)
	}
	if len(pr.Reviewers) > 0 {
		users, teams := []string{}, []string{}
		for _, r := range pr.Reviewers {
			if _, team, ok := strings.Cut(r, "/"); ok {
				teams = append(teams, team)
			} else {
				users = append(users, r)
			}
		}
		_ = p.api.Do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/requested_reviewers", repo, created.Number), map[string]any{"reviewers": users, "team_reviewers": teams}, nil)
	}
	return created.pr(), nil
}

func (p *Provider) FindOpenPR(ctx context.Context, repo, base, head string) (gitprovider.PR, bool, error) {
	owner, _, _ := strings.Cut(repo, "/")
	q := url.Values{"state": {"open"}, "head": {owner + ":" + head}, "base": {base}}
	var pulls []pull
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/pulls?"+q.Encode(), nil, &pulls); err != nil {
		return gitprovider.PR{}, false, err
	}
	if len(pulls) == 0 {
		return gitprovider.PR{}, false, nil
	}
	return pulls[0].pr(), true, nil
}

func (p *Provider) ClosePR(ctx context.Context, repo string, number int, comment string) error {
	if comment != "" {
		if err := p.api.Do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number), map[string]string{"body": comment}, nil); err != nil {
			return err
		}
	}
	return p.api.Do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/pulls/%d", repo, number), map[string]string{"state": "closed"}, nil)
}

func (p *Provider) GetPR(ctx context.Context, repo string, number int) (gitprovider.PR, error) {
	var pl pull
	err := p.api.Do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%d", repo, number), nil, &pl)
	return pl.pr(), err
}

func (p *Provider) ReadFile(ctx context.Context, repo, ref, path string) ([]byte, bool, error) {
	u := url.URL{Path: path}
	data, err := p.api.Raw(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+u.EscapedPath()+"?ref="+url.QueryEscape(ref), nil, "application/vnd.github.raw+json")
	if gitprovider.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (p *Provider) CommitsTouching(ctx context.Context, repo, ref, path string, since time.Time) ([]gitprovider.Commit, error) {
	q := url.Values{"sha": {ref}, "path": {path}, "since": {since.UTC().Format(time.RFC3339)}, "per_page": {"20"}}
	var raw []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message string `json:"message"`
			Author  struct {
				Name string    `json:"name"`
				Date time.Time `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/commits?"+q.Encode(), nil, &raw); err != nil {
		return nil, err
	}
	out := make([]gitprovider.Commit, 0, len(raw))
	for _, c := range raw {
		out = append(out, gitprovider.Commit{SHA: c.SHA, Message: c.Commit.Message, Author: c.Commit.Author.Name, Date: c.Commit.Author.Date})
	}
	return out, nil
}

func (p *Provider) ParseWebhook(header http.Header, body []byte, secret string) (gitprovider.Event, error) {
	if err := gitprovider.VerifyHMAC(secret, body, header.Get("X-Hub-Signature-256")); err != nil {
		return gitprovider.Event{}, err
	}
	return gitprovider.DecodeEvent(header.Get("X-GitHub-Event"), body)
}
