package gitprovider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is the small JSON-over-HTTP helper both providers share.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Auth    func(ctx context.Context, req *http.Request) error
	Accept  string
}

type StatusError struct {
	Status int
	Method string
	URL    string
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.Status, strings.TrimSpace(e.Body))
}

func IsNotFound(err error) bool {
	se, ok := errors.AsType[*StatusError](err)
	return ok && se.Status == http.StatusNotFound
}

// Do sends body as JSON (when not nil) and decodes a JSON response into out (when not nil).
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	raw, err := c.Raw(ctx, method, path, body, "")
	if err != nil {
		return err
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: decoding response: %w", method, path, err)
	}
	return nil
}

func (c *Client) Raw(ctx context.Context, method, path string, body any, accept string) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(payload)
	}
	url := strings.TrimRight(c.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", firstNonEmpty(accept, c.Accept, "application/json"))
	req.Header.Set("User-Agent", "tofy")
	if c.Auth != nil {
		if err := c.Auth(ctx, req); err != nil {
			return nil, err
		}
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		return nil, &StatusError{Status: res.StatusCode, Method: method, URL: url, Body: truncate(string(data), 500)}
	}
	return data, nil
}

// VerifyHMAC checks a hex SHA-256 HMAC, with or without a "sha256=" prefix.
func VerifyHMAC(secret string, body []byte, signature string) error {
	if secret == "" {
		return fmt.Errorf("%w: no webhook secret configured", ErrSignature)
	}
	signature = strings.TrimPrefix(signature, "sha256=")
	got, err := hex.DecodeString(signature)
	if err != nil {
		return ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrSignature
	}
	return nil
}

// Payload is the webhook body shape GitHub and Forgejo/Gitea share.
type Payload struct {
	Action      string `json:"action"`
	Number      int    `json:"number"`
	Ref         string `json:"ref"`
	PullRequest *struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Merged bool   `json:"merged"`
	} `json:"pull_request"`
	Commits []struct {
		Added    []string `json:"added"`
		Removed  []string `json:"removed"`
		Modified []string `json:"modified"`
	} `json:"commits"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func DecodeEvent(kind string, body []byte) (Event, error) {
	var p Payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Event{}, fmt.Errorf("decoding webhook: %w", err)
	}
	ev := Event{Kind: OtherEvent, Repo: p.Repository.FullName}
	switch kind {
	case "ping":
		ev.Kind = PingEvent
	case "pull_request":
		ev.Kind = PullRequestEvent
		ev.PRNumber = p.Number
		if p.PullRequest != nil {
			if ev.PRNumber == 0 {
				ev.PRNumber = p.PullRequest.Number
			}
			ev.PRClosed = p.PullRequest.State == "closed"
			ev.PRMerged = p.PullRequest.Merged
		}
	case "push":
		ev.Kind = PushEvent
		ev.Branch = strings.TrimPrefix(p.Ref, "refs/heads/")
		seen := map[string]bool{}
		for _, c := range p.Commits {
			for _, list := range [][]string{c.Added, c.Removed, c.Modified} {
				for _, path := range list {
					if !seen[path] {
						seen[path] = true
						ev.Paths = append(ev.Paths, path)
					}
				}
			}
		}
	}
	return ev, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
