// Package oidc plugs a generic OpenID Connect provider into Laravel's social login,
// which already handles state and PKCE. Discovery fills in the endpoints.
package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/auth/social"
)

const Provider social.Provider = "oidc"

type Endpoints struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
}

// Discover reads the issuer's discovery document, retrying until timeout so the app
// can start before its identity provider.
func Discover(ctx context.Context, issuer string, timeout time.Duration) (Endpoints, error) {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 5 * time.Second}
	for {
		ep, err := discover(ctx, client, issuer)
		if err == nil || time.Now().After(deadline) {
			return ep, err
		}
		select {
		case <-ctx.Done():
			return ep, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func discover(ctx context.Context, client *http.Client, issuer string) (Endpoints, error) {
	var ep Endpoints
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return ep, err
	}
	res, err := client.Do(req)
	if err != nil {
		return ep, fmt.Errorf("oidc discovery: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ep, fmt.Errorf("oidc discovery: HTTP %d", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(&ep); err != nil {
		return ep, fmt.Errorf("oidc discovery: %w", err)
	}
	if strings.TrimRight(ep.Issuer, "/") != issuer {
		return ep, fmt.Errorf("oidc discovery: issuer %q does not match %q", ep.Issuer, issuer)
	}
	if ep.AuthorizationEndpoint == "" || ep.TokenEndpoint == "" || ep.UserinfoEndpoint == "" {
		return ep, fmt.Errorf("oidc discovery: the document lacks an authorization, token or userinfo endpoint")
	}
	return ep, nil
}

func OAuth2(ep Endpoints, clientID, clientSecret string, scopes []string) social.OAuth2 {
	return social.OAuth2{
		AuthorizeURL: ep.AuthorizationEndpoint,
		TokenURL:     ep.TokenEndpoint,
		Scopes:       scopes,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		User:         social.UserInfo(ep.UserinfoEndpoint),
	}
}

// Groups reads the groups claim, which may be a dotted path such as realm_access.roles.
func Groups(claims map[string]any, claim string) []string {
	var cur any = claims
	for _, part := range strings.Split(claim, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return []string{}
		}
		cur = m[part]
	}
	out := []string{}
	switch v := cur.(type) {
	case []any:
		for _, g := range v {
			if s, ok := g.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	case string:
		for _, g := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			out = append(out, g)
		}
	}
	return out
}
