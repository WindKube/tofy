package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSlackSendsDMAndChannel(t *testing.T) {
	var posted []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxb-test" {
			io.WriteString(w, `{"ok":false,"error":"invalid_auth"}`)
			return
		}
		switch r.URL.Path {
		case "/users.lookupByEmail":
			if r.URL.Query().Get("email") == "dev@example.com" {
				io.WriteString(w, `{"ok":true,"user":{"id":"U1"}}`)
				return
			}
			io.WriteString(w, `{"ok":false,"error":"users_not_found"}`)
		case "/chat.postMessage":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			posted = append(posted, body)
			io.WriteString(w, `{"ok":true}`)
		}
	}))
	defer srv.Close()

	s := NewSlack("xoxb-test", srv.URL)
	got := s.Send(context.Background(), Message{Email: "dev@example.com", Channel: "C1", Text: "hi"})
	if len(got) != 2 || got[0].Err != nil || got[1].Err != nil {
		t.Fatalf("deliveries %+v", got)
	}
	if posted[0]["channel"] != "U1" || posted[1]["channel"] != "C1" {
		t.Fatalf("posted %v", posted)
	}

	got = s.Send(context.Background(), Message{Email: "nobody@example.com", Text: "hi"})
	if len(got) != 1 || got[0].Err == nil {
		t.Fatalf("unknown user must fail: %+v", got)
	}
	if (&Slack{}).Enabled() {
		t.Fatal("no token means disabled")
	}
}
