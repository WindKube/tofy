package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Slack posts with a bot token: a DM to the user found by email, and the channel.
// Needs the chat:write, users:read and users:read.email scopes.
type Slack struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

func NewSlack(token, baseURL string) *Slack {
	if baseURL == "" {
		baseURL = "https://slack.com/api"
	}
	return &Slack{Token: token, BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (s *Slack) Enabled() bool { return s.Token != "" }

func (s *Slack) Send(ctx context.Context, msg Message) []Delivery {
	var out []Delivery
	if msg.Email != "" {
		target := "dm:" + msg.Email
		userID, err := s.lookup(ctx, msg.Email)
		if err == nil {
			err = s.post(ctx, userID, msg.Text)
		}
		out = append(out, Delivery{Target: target, Err: err})
	}
	if msg.Channel != "" {
		out = append(out, Delivery{Target: "channel:" + msg.Channel, Err: s.post(ctx, msg.Channel, msg.Text)})
	}
	return out
}

type slackResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	User  struct {
		ID string `json:"id"`
	} `json:"user"`
}

func (s *Slack) lookup(ctx context.Context, email string) (string, error) {
	var res slackResponse
	if err := s.call(ctx, http.MethodGet, "/users.lookupByEmail?email="+url.QueryEscape(email), nil, &res); err != nil {
		return "", err
	}
	return res.User.ID, nil
}

func (s *Slack) post(ctx context.Context, channel, text string) error {
	body := map[string]any{"channel": channel, "text": text, "unfurl_links": false}
	return s.call(ctx, http.MethodPost, "/chat.postMessage", body, &slackResponse{})
}

func (s *Slack) call(ctx context.Context, method, path string, body any, out *slackResponse) error {
	var reader *bytes.Reader
	if body != nil {
		payload, _ := json.Marshal(body)
		reader = bytes.NewReader(payload)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	res, err := s.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("slack %s: HTTP %d", path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("slack %s: %w", path, err)
	}
	if !out.OK {
		return fmt.Errorf("slack %s: %s", path, out.Error)
	}
	return nil
}
