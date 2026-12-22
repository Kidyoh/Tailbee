//go:build !windows

package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as tailbee, so these tests use the real commands, background hub
// included.
func TestMain(m *testing.M) {
	if os.Getenv("TAILBEE_TEST_MAIN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type cli struct {
	t   *testing.T
	dir string
	env []string
}

func newCLI(t *testing.T) *cli {
	home := t.TempDir()
	c := &cli{t: t, dir: t.TempDir()}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TAILBEE_") && !strings.HasPrefix(kv, "PM2_HOME=") {
			c.env = append(c.env, kv)
		}
	}
	c.env = append(c.env, "TAILBEE_TEST_MAIN=1", "TAILBEE_HOME="+home, "TAILBEE_DOCKER=false", "TAILBEE_NO_BROWSER=1", "PM2_HOME="+filepath.Join(home, "no-pm2"))
	t.Cleanup(func() { c.run("", "stop") })
	return c
}

func (c *cli) run(stdin string, args ...string) (stdout, stderr string, code int) {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir, cmd.Env = c.dir, c.env
	cmd.Stdin = strings.NewReader(stdin)
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		c.t.Fatal(err)
	}
	return o.String(), e.String(), code
}

var linkRe = regexp.MustCompile(`http://\S+/open\?code=\S+`)

// The promise: from nothing to your own app's crash on the page, signed in, in seconds.
func TestFirstMinute(t *testing.T) {
	c := newCLI(t)
	began := time.Now()
	out, errOut, code := c.run("", "run", "--name", "shop", "sh", "-c", `echo "listening on :3000"; echo "TypeError: cart is undefined" >&2; exit 3`)
	if out != "listening on :3000\n" || code != 3 {
		t.Fatalf("the command must behave as without tailbee: %q, exit %d", out, code)
	}
	links := linkRe.FindAllString(errOut, -1)
	if len(links) != 2 || !strings.Contains(errOut, "exited with code 3") {
		t.Fatalf("a link at the start and after the crash:\n%s", errOut)
	}
	u, _ := url.Parse(links[1])
	jar, _ := cookiejar.New(nil)
	web := &http.Client{Jar: jar}
	get := func(client *http.Client, path string) (int, string) {
		res, err := client.Get(u.Scheme + "://" + u.Host + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, _ := get(web, "/api/v1/containers"); code != http.StatusUnauthorized {
		t.Fatalf("without the link: %d, want 401", code)
	}
	res, err := web.Get(links[1])
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Request.URL.RequestURI(); got != "/logs?c=shop" {
		t.Errorf("the link opens %s", got)
	}
	found := false
	for i := 0; i < 50 && !found; i++ {
		_, body := get(web, "/api/v1/logs/search?q="+url.QueryEscape("container:shop level:error"))
		found = strings.Contains(body, "cart is undefined")
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatal("the crash is not searchable as an error")
	}
	took := time.Since(began)
	t.Logf("from nothing to a searchable crash: %s", took.Round(time.Millisecond))
	if took > 20*time.Second {
		t.Errorf("the first minute took %s", took)
	}
	var list []struct {
		Name, State string
		ExitCode    int
	}
	_, body := get(web, "/api/v1/containers")
	if json.Unmarshal([]byte(body), &list) != nil || len(list) != 1 || list[0].State != "exited" || list[0].ExitCode != 3 {
		t.Errorf("source: %s", body)
	}

	// A link works once, and never sends the browser to another site.
	stranger := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ = stranger.Get(links[1])
	res.Body.Close()
	if len(res.Cookies()) != 0 {
		t.Error("a used link signed someone in")
	}
	for _, to := range []string{"//evil.example", `/\evil.example`, "https://evil.example"} {
		res, _ = stranger.Get(u.Scheme + "://" + u.Host + "/open?to=" + url.QueryEscape(to))
		res.Body.Close()
		if loc := res.Header.Get("Location"); loc != "/" {
			t.Errorf("redirects %q to %q", to, loc)
		}
	}
	if fi, err := os.Stat(filepath.Join(envOf(c, "TAILBEE_HOME"), "local.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("credentials file: %v %v", fi, err)
	}

	// Piped output uses the same hub.
	if out, _, _ := c.run("one\ntwo\n", "pipe", "--name", "piped"); out != "one\ntwo\n" {
		t.Errorf("pipe passes on %q", out)
	}
	if out, _, code := c.run("", "stop"); code != 0 || !strings.Contains(out, "stopped") {
		t.Errorf("stop: %q", out)
	}
	if left, _ := os.ReadDir(c.dir); len(left) != 0 {
		t.Errorf("left files in the project: %v", left)
	}
}

func envOf(c *cli, k string) string {
	for _, kv := range c.env {
		if v, ok := strings.CutPrefix(kv, k+"="); ok {
			return v
		}
	}
	return ""
}

func TestMistakesComeWithTheirFix(t *testing.T) {
	c := newCLI(t)
	for _, x := range []struct {
		args []string
		want string
	}{
		{[]string{"stauts"}, "did you mean tailbee status?"},
		{[]string{"sh", "x.sh"}, "tailbee run sh x.sh"},
		{[]string{"run"}, "tailbee run npm run dev"},
		{[]string{"run", "no-such-command"}, `can't find the command "no-such-command"`},
		{[]string{"status"}, "sudo tailbee setup"},
	} {
		if _, errOut, code := c.run("", x.args...); code == 0 || !strings.Contains(errOut, x.want) {
			t.Errorf("%q: exit %d, %q", x.args, code, errOut)
		}
	}
	if left, _ := os.ReadDir(c.dir); len(left) != 0 {
		t.Errorf("left files behind: %v", left)
	}
}
