package forgejo

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/gitprovider"
)

func TestCommitFilesPicksOperations(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token tok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/repos/org/infra/contents/x/exists.tf":
			io.WriteString(w, `{"type":"file","sha":"abc","content":"eD0x"}`)
		case "POST /api/v1/repos/org/infra/contents":
			json.NewDecoder(r.Body).Decode(&got)
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(srv.URL, "tok")
	changes := []gitprovider.Change{
		{Path: "x/new.tf", Content: "a"},
		{Path: "x/exists.tf", Content: "b"},
		{Path: "x/exists.tf", Delete: true},
		{Path: "x/gone.tf", Delete: true},
	}
	if err := p.CommitFiles(context.Background(), "org/infra", "main", "tofy/request-1", "msg", changes); err != nil {
		t.Fatal(err)
	}
	files := got["files"].([]any)
	ops := []string{}
	for _, f := range files {
		ops = append(ops, f.(map[string]any)["operation"].(string))
	}
	if len(ops) != 3 || ops[0] != "create" || ops[1] != "update" || ops[2] != "delete" {
		t.Fatalf("ops %v", ops)
	}
	if got["new_branch"] != "tofy/request-1" || got["branch"] != "main" {
		t.Fatalf("branches %v", got)
	}

	content, exists, err := p.ReadFile(context.Background(), "org/infra", "main", "x/exists.tf")
	if err != nil || !exists || string(content) != "x=1" {
		t.Fatalf("read %q %v %v", content, exists, err)
	}
	if _, exists, err := p.ReadFile(context.Background(), "org/infra", "main", "x/none.tf"); exists || err != nil {
		t.Fatalf("missing %v %v", exists, err)
	}
}

func TestParseWebhook(t *testing.T) {
	body := []byte(`{"action":"closed","number":9,"pull_request":{"number":9,"state":"closed","merged":false},"repository":{"full_name":"org/infra"}}`)
	mac := hmac.New(sha256.New, []byte("k"))
	mac.Write(body)
	h := http.Header{}
	h.Set("X-Forgejo-Event", "pull_request")
	h.Set("X-Forgejo-Signature", hex.EncodeToString(mac.Sum(nil)))
	ev, err := New("http://x", "").ParseWebhook(h, body, "k")
	if err != nil || !ev.PRClosed || ev.PRMerged || ev.PRNumber != 9 {
		t.Fatalf("%+v %v", ev, err)
	}
	if _, err := New("http://x", "").ParseWebhook(h, body, ""); err == nil {
		t.Fatal("an empty secret must reject webhooks")
	}
}

func TestBranchExists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/repos/org/infra/branches/tofy/request-1":
			io.WriteString(w, `{"name":"tofy/request-1"}`)
		case "GET /api/v1/repos/org/infra/branches/broken":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(srv.URL, "tok")
	ctx := context.Background()
	if ok, err := p.BranchExists(ctx, "org/infra", "tofy/request-1"); err != nil || !ok {
		t.Fatalf("existing branch: %v %v", ok, err)
	}
	if ok, err := p.BranchExists(ctx, "org/infra", "tofy/request-2"); err != nil || ok {
		t.Fatalf("missing branch: %v %v", ok, err)
	}
	if _, err := p.BranchExists(ctx, "org/infra", "broken"); err == nil {
		t.Fatal("a server error must not read as a missing branch")
	}
}

func TestFindOpenPR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/repos/org/infra/pulls/main/tofy/request-1":
			io.WriteString(w, `{"number":3,"html_url":"http://f/pulls/3","state":"open"}`)
		case "GET /api/v1/repos/org/infra/pulls/main/tofy/request-2":
			io.WriteString(w, `{"number":4,"html_url":"http://f/pulls/4","state":"closed"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := New(srv.URL, "tok")
	ctx := context.Background()
	if pr, ok, err := p.FindOpenPR(ctx, "org/infra", "main", "tofy/request-1"); err != nil || !ok || pr.Number != 3 {
		t.Fatalf("open PR: %+v %v %v", pr, ok, err)
	}
	if _, ok, err := p.FindOpenPR(ctx, "org/infra", "main", "tofy/request-2"); err != nil || ok {
		t.Fatalf("a closed PR is not open: %v %v", ok, err)
	}
	if _, ok, err := p.FindOpenPR(ctx, "org/infra", "main", "tofy/request-3"); err != nil || ok {
		t.Fatalf("no PR: %v %v", ok, err)
	}
}
