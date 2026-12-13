package drift

import (
	"context"
	"errors"
	"testing"
)

func TestCheck(t *testing.T) {
	tracked := []Tracked{{Path: "a/main.tf", SHA256: Sum("x = 1\n")}, {Path: "a/vars.tf", SHA256: Sum("y = 2\n")}}
	repo := func(files map[string]string) Reader {
		return func(_ context.Context, p string) ([]byte, bool, error) {
			c, ok := files[p]
			return []byte(c), ok, nil
		}
	}
	ctx := context.Background()

	res, _ := Check(ctx, tracked, repo(map[string]string{"a/main.tf": "x = 1\r\n", "a/vars.tf": "y = 2"}))
	if res.Drifted() || res.AllMissing() {
		t.Fatalf("unchanged files reported as drift: %+v", res)
	}

	res, _ = Check(ctx, tracked, repo(map[string]string{"a/main.tf": "x = 3\n", "a/vars.tf": "y = 2\n"}))
	if !res.Drifted() || len(res.Modified) != 1 || res.Modified[0] != "a/main.tf" {
		t.Fatalf("modified not detected: %+v", res)
	}

	res, _ = Check(ctx, tracked, repo(map[string]string{"a/vars.tf": "y = 2\n"}))
	if !res.Drifted() || res.AllMissing() || len(res.Missing) != 1 {
		t.Fatalf("partial deletion: %+v", res)
	}

	res, _ = Check(ctx, tracked, repo(map[string]string{}))
	if !res.AllMissing() || res.Drifted() {
		t.Fatalf("full deletion: %+v", res)
	}

	boom := errors.New("boom")
	if _, err := Check(ctx, tracked, func(context.Context, string) ([]byte, bool, error) { return nil, false, boom }); !errors.Is(err, boom) {
		t.Fatalf("read error lost: %v", err)
	}
}
