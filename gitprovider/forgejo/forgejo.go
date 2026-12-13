// Package forgejo talks to Forgejo and Gitea through their v1 REST API with a token.
package forgejo

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"app/gitprovider"
)

type Provider struct {
	api *gitprovider.Client
}

func New(baseURL, token string) *Provider {
	return &Provider{api: &gitprovider.Client{
		BaseURL: baseURL + "/api/v1",
		Auth: func(_ context.Context, req *http.Request) error {
			if token == "" {
				return fmt.Errorf("forgejo: no token configured")
			}
			req.Header.Set("Authorization", "token "+token)
			return nil
		},
	}}
}

type contentFile struct {
	Type    string `json:"type"`
	SHA     string `json:"sha"`
	Content string `json:"content"`
}

func (p *Provider) CommitFiles(ctx context.Context, repo, base, branch, message string, changes []gitprovider.Change) error {
	type fileOp struct {
		Operation string `json:"operation"`
		Path      string `json:"path"`
		Content   string `json:"content,omitempty"`
		SHA       string `json:"sha,omitempty"`
	}
	var ops []fileOp
	for _, c := range changes {
		existing, err := p.content(ctx, repo, base, c.Path)
		if err != nil && !gitprovider.IsNotFound(err) {
			return err
		}
		exists := err == nil
		switch {
		case c.Delete && exists:
			ops = append(ops, fileOp{Operation: "delete", Path: c.Path, SHA: existing.SHA})
		case c.Delete:
		case exists:
			ops = append(ops, fileOp{Operation: "update", Path: c.Path, SHA: existing.SHA, Content: b64(c.Content)})
		default:
			ops = append(ops, fileOp{Operation: "create", Path: c.Path, Content: b64(c.Content)})
		}
	}
	if len(ops) == 0 {
		return fmt.Errorf("forgejo: nothing to commit")
	}
	body := map[string]any{"branch": base, "new_branch": branch, "message": message, "files": ops}
	return p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/contents", body, nil)
}

func (p *Provider) BranchExists(ctx context.Context, repo, branch string) (bool, error) {
	err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/branches/"+escapePath(branch), nil, nil)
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
	body := map[string]any{"title": pr.Title, "body": pr.Body, "head": pr.Head, "base": pr.Base}
	if ids, err := p.labelIDs(ctx, repo, pr.Labels); err == nil && len(ids) > 0 {
		body["labels"] = ids
	}
	var created pull
	if err := p.api.Do(ctx, http.MethodPost, "/repos/"+repo+"/pulls", body, &created); err != nil {
		return gitprovider.PR{}, err
	}
	if len(pr.Reviewers) > 0 {
		_ = p.api.Do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls/%d/requested_reviewers", repo, created.Number), map[string]any{"reviewers": pr.Reviewers}, nil)
	}
	return created.pr(), nil
}

func (p *Provider) labelIDs(ctx context.Context, repo string, names []string) ([]int64, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var labels []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/labels?limit=100", nil, &labels); err != nil {
		return nil, err
	}
	var ids []int64
	for _, l := range labels {
		if slices.Contains(names, l.Name) {
			ids = append(ids, l.ID)
		}
	}
	return ids, nil
}

func (p *Provider) FindOpenPR(ctx context.Context, repo, base, head string) (gitprovider.PR, bool, error) {
	var pl pull
	err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/pulls/"+escapePath(base)+"/"+escapePath(head), nil, &pl)
	if gitprovider.IsNotFound(err) {
		return gitprovider.PR{}, false, nil
	}
	if err != nil {
		return gitprovider.PR{}, false, err
	}
	return pl.pr(), pl.State == "open", nil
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
	f, err := p.content(ctx, repo, ref, path)
	if gitprovider.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if f.Type != "file" {
		return nil, false, nil
	}
	data, err := base64.StdEncoding.DecodeString(f.Content)
	return data, true, err
}

func (p *Provider) content(ctx context.Context, repo, ref, path string) (contentFile, error) {
	var f contentFile
	err := p.api.Do(ctx, http.MethodGet, "/repos/"+repo+"/contents/"+escapePath(path)+"?ref="+url.QueryEscape(ref), nil, &f)
	return f, err
}

func (p *Provider) CommitsTouching(ctx context.Context, repo, ref, path string, since time.Time) ([]gitprovider.Commit, error) {
	q := url.Values{"sha": {ref}, "path": {path}, "limit": {"20"}, "stat": {"false"}, "files": {"false"}}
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
	var out []gitprovider.Commit
	for _, c := range raw {
		if c.Commit.Author.Date.Before(since) {
			continue
		}
		out = append(out, gitprovider.Commit{SHA: c.SHA, Message: c.Commit.Message, Author: c.Commit.Author.Name, Date: c.Commit.Author.Date})
	}
	return out, nil
}

func (p *Provider) ParseWebhook(header http.Header, body []byte, secret string) (gitprovider.Event, error) {
	sig := header.Get("X-Forgejo-Signature")
	if sig == "" {
		sig = header.Get("X-Gitea-Signature")
	}
	if err := gitprovider.VerifyHMAC(secret, body, sig); err != nil {
		return gitprovider.Event{}, err
	}
	kind := header.Get("X-Forgejo-Event")
	if kind == "" {
		kind = header.Get("X-Gitea-Event")
	}
	return gitprovider.DecodeEvent(kind, body)
}

func b64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func escapePath(p string) string {
	u := url.URL{Path: p}
	return u.EscapedPath()
}
