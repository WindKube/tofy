// Package fakegit is an in-memory git host for feature tests.
package fakegit

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"app/gitprovider"
)

type Host struct {
	mu       sync.Mutex
	files    map[string]map[string]string
	prs      map[int]*PR
	next     int
	Commits  int
	Closed   []int
	failOpen int
	loseOpen int

	// BeforeOpenPR, when set, runs at the start of every OpenPR call.
	BeforeOpenPR func()
}

type PR struct {
	gitprovider.NewPR
	gitprovider.PR
}

var ErrUnavailable = errors.New("fakegit: 502 bad gateway")

func New() *Host {
	return &Host{files: map[string]map[string]string{"main": {}}, prs: map[int]*PR{}, next: 1}
}

// Put writes a file on a branch, as a hand edit on the git host would.
func (h *Host) Put(branch, path, content string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.files[branch] == nil {
		h.files[branch] = map[string]string{}
	}
	h.files[branch][path] = content
}

// LoseOpenPRResponse makes the next n OpenPR calls open the PR but report an
// error, as when a worker dies before it records the PR.
func (h *Host) LoseOpenPRResponse(n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.loseOpen = n
}

// FailOpenPR makes the next n OpenPR calls fail as a flaky host would.
func (h *Host) FailOpenPR(n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failOpen = n
}

func (h *Host) Branches() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for b := range h.files {
		if b != "main" {
			out = append(out, b)
		}
	}
	return out
}

func (h *Host) PRs() []PR {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []PR
	for i := 1; i < h.next; i++ {
		out = append(out, *h.prs[i])
	}
	return out
}

func (h *Host) OpenPRs() int {
	n := 0
	for _, pr := range h.PRs() {
		if pr.Open {
			n++
		}
	}
	return n
}

func (h *Host) CommitFiles(_ context.Context, _, base, branch, _ string, changes []gitprovider.Change) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.files[branch]; ok {
		return fmt.Errorf("fakegit: branch %s already exists", branch)
	}
	tree := map[string]string{}
	for p, c := range h.files[base] {
		tree[p] = c
	}
	for _, c := range changes {
		if c.Delete {
			delete(tree, c.Path)
		} else {
			tree[c.Path] = c.Content
		}
	}
	h.files[branch] = tree
	h.Commits++
	return nil
}

func (h *Host) BranchExists(_ context.Context, _, branch string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.files[branch]
	return ok, nil
}

func (h *Host) OpenPR(_ context.Context, _ string, pr gitprovider.NewPR) (gitprovider.PR, error) {
	if h.BeforeOpenPR != nil {
		h.BeforeOpenPR()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failOpen > 0 {
		h.failOpen--
		return gitprovider.PR{}, ErrUnavailable
	}
	for _, existing := range h.prs {
		if existing.Head == pr.Head && existing.Open {
			return gitprovider.PR{}, fmt.Errorf("fakegit: a PR for %s is already open", pr.Head)
		}
	}
	n := h.next
	h.next++
	h.prs[n] = &PR{NewPR: pr, PR: gitprovider.PR{Number: n, URL: fmt.Sprintf("https://git.example.com/pulls/%d", n), Open: true}}
	if h.loseOpen > 0 {
		h.loseOpen--
		return gitprovider.PR{}, ErrUnavailable
	}
	return h.prs[n].PR, nil
}

func (h *Host) FindOpenPR(_ context.Context, _, base, head string) (gitprovider.PR, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, pr := range h.prs {
		if pr.Head == head && pr.Base == base && pr.Open {
			return pr.PR, true, nil
		}
	}
	return gitprovider.PR{}, false, nil
}

func (h *Host) ClosePR(_ context.Context, _ string, number int, _ string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	pr, ok := h.prs[number]
	if !ok {
		return fmt.Errorf("fakegit: no PR %d", number)
	}
	pr.Open = false
	h.Closed = append(h.Closed, number)
	return nil
}

// Merge applies a PR's branch to main.
func (h *Host) Merge(number int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	pr := h.prs[number]
	pr.Open, pr.Merged = false, true
	h.files["main"] = h.files[pr.Head]
}

func (h *Host) GetPR(_ context.Context, _ string, number int) (gitprovider.PR, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	pr, ok := h.prs[number]
	if !ok {
		return gitprovider.PR{}, fmt.Errorf("fakegit: no PR %d", number)
	}
	return pr.PR, nil
}

func (h *Host) ReadFile(_ context.Context, _, ref, path string) ([]byte, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c, ok := h.files[ref][path]
	return []byte(c), ok, nil
}

func (h *Host) CommitsTouching(context.Context, string, string, string, time.Time) ([]gitprovider.Commit, error) {
	return nil, nil
}

func (h *Host) ParseWebhook(http.Header, []byte, string) (gitprovider.Event, error) {
	return gitprovider.Event{}, errors.New("fakegit: no webhooks")
}
