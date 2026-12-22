package run

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kidyoh/tailbee/internal/ingest"
)

func TestName(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"npm", "run", "dev"}, "shop-dev"},
		{[]string{"npm", "run", "build:css"}, "shop-build-css"},
		{[]string{"npm", "start"}, "shop-start"},
		{[]string{"python", "-u", "worker.py"}, "shop-worker"},
		{[]string{"go", "run", "."}, "shop-go"},
		{[]string{"go", "run", "./cmd/api"}, "shop-api"},
		{[]string{"node", "--watch", "src/server.js", "8080"}, "shop-server"},
		{[]string{"./bin/shop"}, "shop"},
		{[]string{"cargo", "run"}, "shop-cargo"},
		{nil, "shop"},
	} {
		if got := Name("shop", c.argv); got != c.want {
			t.Errorf("%q: %q, want %q", c.argv, got, c.want)
		}
	}
}

func TestProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "my repo")
	sub := filepath.Join(root, "packages", "web")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Mkdir(filepath.Join(root, ".git"), 0o755)
	if got := Project(sub); got != "my-repo" {
		t.Errorf("inside a repository: %q", got)
	}
	_ = os.WriteFile(filepath.Join(sub, "package.json"), []byte(`{"name":"@acme/storefront"}`), 0o644)
	if got := Project(sub); got != "storefront" {
		t.Errorf("with package.json: %q", got)
	}
}

func TestTeeKeepsTheOutputUntouchedAndSplitsLines(t *testing.T) {
	var out bytes.Buffer
	q := NewQueue(10)
	tee := &Tee{Out: &out, Queue: q}
	in := "one\r\ntw"
	_, _ = tee.Write([]byte(in))
	_, _ = tee.Write([]byte("o\n\n 10%\r 50%\r100%\nlast"))
	tee.Close()
	q.Close()
	if out.String() != in+"o\n\n 10%\r 50%\r100%\nlast" {
		t.Fatalf("output changed: %q", out.String())
	}
	var got []string
	q.Drain(context.Background(), func(l ingest.RawLine) error { got = append(got, l.Line); return nil })
	want := []string{"one", "two", "100%", "last"}
	if len(got) != len(want) {
		t.Fatalf("lines: %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("lines: %q, want %q", got, want)
		}
	}
}

// A hub that isn't taking lines must never block the command.
func TestFullQueueDropsInsteadOfBlocking(t *testing.T) {
	q := NewQueue(2)
	tee := &Tee{Out: &bytes.Buffer{}, Queue: q}
	_, _ = tee.Write([]byte("1\n2\n3\n4\n"))
	if q.Dropped.Load() != 2 || q.Total.Load() != 4 {
		t.Fatalf("dropped %d of %d", q.Dropped.Load(), q.Total.Load())
	}
}
