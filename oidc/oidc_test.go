package oidc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestGroups(t *testing.T) {
	claims := map[string]any{
		"groups":       []any{"devops", "admins", 3},
		"realm_access": map[string]any{"roles": []any{"r1"}},
		"csv":          "a,b c",
	}
	if g := Groups(claims, "groups"); !slices.Equal(g, []string{"devops", "admins"}) {
		t.Errorf("groups %v", g)
	}
	if g := Groups(claims, "realm_access.roles"); !slices.Equal(g, []string{"r1"}) {
		t.Errorf("nested %v", g)
	}
	if g := Groups(claims, "csv"); !slices.Equal(g, []string{"a", "b", "c"}) {
		t.Errorf("csv %v", g)
	}
	if g := Groups(claims, "missing"); len(g) != 0 {
		t.Errorf("missing %v", g)
	}
}

func TestDiscover(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"issuer":"`+srv.URL+`","authorization_endpoint":"a","token_endpoint":"t","userinfo_endpoint":"u"}`)
	}))
	defer srv.Close()
	ep, err := Discover(context.Background(), srv.URL, time.Second)
	if err != nil || ep.TokenEndpoint != "t" {
		t.Fatalf("%+v %v", ep, err)
	}
	if _, err := Discover(context.Background(), srv.URL+"/other", 0); err == nil {
		t.Fatal("issuer mismatch must fail")
	}
}
