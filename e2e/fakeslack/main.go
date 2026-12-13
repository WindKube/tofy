// Command fakeslack is a test double for the two Slack Web API methods Tofy calls.
// GET /messages returns everything posted; DELETE /messages clears it.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
)

type message struct {
	Channel string `json:"channel"`
	Text    string `json:"text"`
}

var users = map[string]string{
	"admin@example.com":    "UADMIN",
	"dev@example.com":      "UDEV",
	"outsider@example.com": "UOUTSIDER",
}

func main() {
	var mu sync.Mutex
	posted := []message{}

	http.HandleFunc("/api/users.lookupByEmail", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r) {
			reply(w, map[string]any{"ok": false, "error": "invalid_auth"})
			return
		}
		id, ok := users[r.URL.Query().Get("email")]
		if !ok {
			reply(w, map[string]any{"ok": false, "error": "users_not_found"})
			return
		}
		reply(w, map[string]any{"ok": true, "user": map[string]string{"id": id}})
	})
	http.HandleFunc("/api/chat.postMessage", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r) {
			reply(w, map[string]any{"ok": false, "error": "invalid_auth"})
			return
		}
		var m message
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil || m.Channel == "" {
			reply(w, map[string]any{"ok": false, "error": "invalid_arguments"})
			return
		}
		mu.Lock()
		posted = append(posted, m)
		mu.Unlock()
		reply(w, map[string]any{"ok": true, "channel": m.Channel})
	})
	http.HandleFunc("/messages", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodDelete {
			posted = []message{}
		}
		reply(w, posted)
	})
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func authorized(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Authorization"), "Bearer xoxb-")
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
