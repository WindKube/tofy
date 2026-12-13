package drift

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

type Tracked struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Result struct {
	Modified []string `json:"modified"`
	Missing  []string `json:"missing"`
	Total    int      `json:"total"`
}

func (r Result) AllMissing() bool {
	return r.Total > 0 && len(r.Missing) == r.Total
}

// Drifted is true when anything changed but the files are not simply all gone.
func (r Result) Drifted() bool {
	return len(r.Modified) > 0 || (len(r.Missing) > 0 && !r.AllMissing())
}

// Reader returns a file's content at the base branch, or exists=false when it is gone.
type Reader func(ctx context.Context, path string) (content []byte, exists bool, err error)

func Check(ctx context.Context, tracked []Tracked, read Reader) (Result, error) {
	res := Result{Total: len(tracked), Modified: []string{}, Missing: []string{}}
	for _, t := range tracked {
		content, exists, err := read(ctx, t.Path)
		if err != nil {
			return res, err
		}
		if !exists {
			res.Missing = append(res.Missing, t.Path)
			continue
		}
		if Sum(string(content)) != t.SHA256 {
			res.Modified = append(res.Modified, t.Path)
		}
	}
	return res, nil
}

// Sum hashes content with line endings and trailing newlines normalized, so a
// formatter or a git client's autocrlf does not count as drift.
func Sum(content string) string {
	normalized := strings.TrimRight(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	h := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(h[:])
}
