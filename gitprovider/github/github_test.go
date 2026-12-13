package github

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"app/gitprovider"
)

func TestAppCommitAndPR(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))

	var mu sync.Mutex
	var tree map[string]any
	auth := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		auth[r.Method+" "+r.URL.Path] = r.Header.Get("Authorization")
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/acme/infra/installation":
			io.WriteString(w, `{"id": 42}`)
		case "POST /app/installations/42/access_tokens":
			io.WriteString(w, `{"token": "inst-token", "expires_at": "`+time.Now().Add(time.Hour).Format(time.RFC3339)+`"}`)
		case "GET /repos/acme/infra/git/ref/heads/main":
			io.WriteString(w, `{"object": {"sha": "base-sha"}}`)
		case "GET /repos/acme/infra/git/commits/base-sha":
			io.WriteString(w, `{"tree": {"sha": "base-tree"}}`)
		case "POST /repos/acme/infra/git/trees":
			json.NewDecoder(r.Body).Decode(&tree)
			io.WriteString(w, `{"sha": "new-tree"}`)
		case "POST /repos/acme/infra/git/commits":
			io.WriteString(w, `{"sha": "new-commit"}`)
		case "POST /repos/acme/infra/git/refs":
			io.WriteString(w, `{}`)
		case "POST /repos/acme/infra/pulls":
			io.WriteString(w, `{"number": 5, "html_url": "https://gh/acme/infra/pull/5", "state": "open"}`)
		case "POST /repos/acme/infra/issues/5/labels", "POST /repos/acme/infra/pulls/5/requested_reviewers":
			io.WriteString(w, `{}`)
		case "GET /repos/acme/infra/contents/a/main.tf":
			io.WriteString(w, "x = 1\n")
		case "GET /repos/acme/infra/pulls":
			if r.URL.Query().Get("head") == "acme:tofy/request-1" && r.URL.Query().Get("state") == "open" && r.URL.Query().Get("base") == "main" {
				io.WriteString(w, `[{"number": 5, "html_url": "https://gh/acme/infra/pull/5", "state": "open"}]`)
			} else {
				io.WriteString(w, `[]`)
			}
		case "GET /repos/acme/infra/git/ref/heads/tofy/request-1":
			io.WriteString(w, `{"ref": "refs/heads/tofy/request-1"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p, err := NewApp(srv.URL, 7, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	changes := []gitprovider.Change{{Path: "a/main.tf", Content: "x = 1\n"}, {Path: "a/old.tf", Delete: true}}
	if err := p.CommitFiles(ctx, "acme/infra", "main", "tofy/request-1", "msg", changes); err != nil {
		t.Fatal(err)
	}
	entries := tree["tree"].([]any)
	if del := entries[1].(map[string]any); del["sha"] != nil || del["path"] != "a/old.tf" {
		t.Fatalf("delete entry must carry sha: null, got %v", del)
	} else if _, has := del["sha"]; !has {
		t.Fatal("delete entry lacks the sha key")
	}
	pr, err := p.OpenPR(ctx, "acme/infra", gitprovider.NewPR{Title: "t", Head: "tofy/request-1", Base: "main", Labels: []string{"tofy"}, Reviewers: []string{"alice", "acme/devops"}})
	if err != nil || pr.Number != 5 || !pr.Open {
		t.Fatalf("pr %+v %v", pr, err)
	}
	content, exists, err := p.ReadFile(ctx, "acme/infra", "main", "a/main.tf")
	if err != nil || !exists || string(content) != "x = 1\n" {
		t.Fatalf("read %q %v %v", content, exists, err)
	}
	if _, exists, err := p.ReadFile(ctx, "acme/infra", "main", "a/gone.tf"); err != nil || exists {
		t.Fatalf("missing file: %v %v", exists, err)
	}
	if ok, err := p.BranchExists(ctx, "acme/infra", "tofy/request-1"); err != nil || !ok {
		t.Fatalf("existing branch: %v %v", ok, err)
	}
	if ok, err := p.BranchExists(ctx, "acme/infra", "tofy/request-2"); err != nil || ok {
		t.Fatalf("missing branch: %v %v", ok, err)
	}
	if found, ok, err := p.FindOpenPR(ctx, "acme/infra", "main", "tofy/request-1"); err != nil || !ok || found.Number != 5 {
		t.Fatalf("open PR: %+v %v %v", found, ok, err)
	}
	if _, ok, err := p.FindOpenPR(ctx, "acme/infra", "main", "tofy/request-2"); err != nil || ok {
		t.Fatalf("no PR: %v %v", ok, err)
	}
	if got := auth["POST /repos/acme/infra/pulls"]; got != "Bearer inst-token" {
		t.Fatalf("repo calls must use the installation token, got %q", got)
	}
	if got := auth["POST /app/installations/42/access_tokens"]; !strings.HasPrefix(got, "Bearer ey") {
		t.Fatalf("app calls must use a JWT, got %q", got)
	}
}

func TestParseWebhook(t *testing.T) {
	p := NewToken("", "pat")
	body := []byte(`{"action":"closed","number":3,"pull_request":{"number":3,"state":"closed","merged":true},"repository":{"full_name":"acme/infra"}}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	h := http.Header{}
	h.Set("X-GitHub-Event", "pull_request")
	h.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

	ev, err := p.ParseWebhook(h, body, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != gitprovider.PullRequestEvent || ev.PRNumber != 3 || !ev.PRClosed || !ev.PRMerged || ev.Repo != "acme/infra" {
		t.Fatalf("event %+v", ev)
	}
	if _, err := p.ParseWebhook(h, body, "other"); err == nil {
		t.Fatal("wrong secret must fail")
	}

	push := []byte(`{"ref":"refs/heads/main","commits":[{"added":["a"],"modified":["b"],"removed":["a"]}],"repository":{"full_name":"acme/infra"}}`)
	mac = hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(push)
	h.Set("X-GitHub-Event", "push")
	h.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	ev, err = p.ParseWebhook(h, push, "s3cret")
	if err != nil || ev.Kind != gitprovider.PushEvent || ev.Branch != "main" || len(ev.Paths) != 2 {
		t.Fatalf("push %+v %v", ev, err)
	}
}
