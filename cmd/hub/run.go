package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kidyoh/tailbee/internal/files"
	"github.com/kidyoh/tailbee/internal/fleet"
	"github.com/kidyoh/tailbee/internal/ingest"
	"github.com/kidyoh/tailbee/internal/model"
	"github.com/kidyoh/tailbee/internal/run"
	"github.com/kidyoh/tailbee/internal/storage"
)

// exitCode makes tailbee exit like the command it ran, without a message.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

const runUsage = `usage: tailbee run [--name NAME] <command> [arguments]

Runs a command exactly as you typed it, and collects its output in Tailbee on this computer.
The command never waits for Tailbee.

  tailbee run npm run dev
  tailbee run --name api python server.py
`

// session is one source feeding the local hub from the side.
type session struct {
	name   string
	queue  *run.Queue
	ready  chan struct{} // closed when connected, or given up
	agent  *fleet.Agent
	source int64
	err    error
	link   string
	ctx    context.Context
	stop   context.CancelFunc
	sent   chan struct{} // the queue is drained
	done   chan struct{} // the last batch is out
	errs   atomic.Int64
}

func runSession(name, command, dir string) *session {
	s := &session{name: name, queue: run.NewQueue(50_000), ready: make(chan struct{}), sent: make(chan struct{}), done: make(chan struct{})}
	s.ctx, s.stop = context.WithCancel(context.Background())
	sum := sha256.Sum256([]byte(dir + "\x00" + name))
	c := model.Container{ID: "run:" + localName() + "/" + hex.EncodeToString(sum[:8]), Name: name, Image: command, Project: run.Project(dir), Service: name,
		State: model.StateRunning, CreatedAt: time.Now(), StartedAt: time.Now(), Labels: map[string]string{"command": command, "dir": dir}}
	go func() {
		defer close(s.sent)
		s.err = s.connect(c)
		close(s.ready)
		if s.err != nil {
			close(s.done)
			return
		}
		s.agent.RecordEvent(s.ctx, storage.Event{TS: time.Now(), SourceID: s.source, Kind: storage.EventStart, Message: "started " + command})
		s.queue.Drain(s.ctx, func(l ingest.RawLine) error {
			l.SourceID = s.source
			return s.agent.Submit(s.ctx, l)
		})
	}()
	return s
}

func (s *session) connect(c model.Container) error {
	ag, err := ensureLocal(s.ctx)
	if err != nil {
		return err
	}
	s.agent = ag
	go func() { _ = ag.Run(s.ctx); close(s.done) }()
	if s.source, err = ag.Register(s.ctx, c); err != nil {
		return err
	}
	if l, err := ag.AskLocal(s.ctx, "link"); err == nil {
		s.link = openURL(fleet.LocalHub(localFile()), l.Code, s.path(""))
	}
	return nil
}

// path is this source's page in the UI.
func (s *session) path(q string) string {
	v := url.Values{"c": {s.name}}
	if q != "" {
		v.Set("q", q)
	}
	return "/logs?" + v.Encode()
}

// connected waits up to d for the hub.
func (s *session) connected(d time.Duration) bool {
	select {
	case <-s.ready:
		return s.err == nil
	case <-time.After(d):
		return false
	}
}

// finish sends what is left, for a few seconds at most.
func (s *session) finish(ev storage.Event) {
	s.queue.Close()
	if s.connected(3 * time.Second) {
		select {
		case <-s.sent:
		case <-time.After(3 * time.Second):
		}
		ev.SourceID, ev.TS = s.source, time.Now()
		s.agent.Update(s.source, func(c *model.Container) {
			c.State, c.ExitCode, c.FinishedAt = model.StateExited, ev.ExitCode, ev.TS
		})
		s.agent.RecordEvent(s.ctx, ev)
	}
	s.stop() // the agent flushes its last batch
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
	}
}

// note prints Tailbee's own lines, always on stderr so they never mix into piped output.
func note(format string, a ...any) {
	mark := "⬢"
	if isTerminal(os.Stderr) && os.Getenv("NO_COLOR") == "" {
		mark = "\x1b[33m⬢\x1b[0m"
	}
	fmt.Fprintf(os.Stderr, "%s %s\n", mark, fmt.Sprintf(format, a...))
}

// announce says where the logs are, once known.
func (s *session) announce(quiet bool) {
	if quiet {
		return
	}
	say := func() {
		if s.err != nil {
			note("not collecting logs: %v", s.err)
			return
		}
		note("%s is in Tailbee: %s", s.name, s.link)
	}
	if s.connected(2 * time.Second) {
		say()
		return
	}
	go func() { <-s.ready; say() }()
}

func runRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, runUsage); fs.PrintDefaults() }
	name := fs.String("name", "", "name shown in Tailbee (default: from the project and command)")
	quiet := fs.Bool("quiet", false, "don't print Tailbee's own lines")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return exitCode(2)
	}
	argv := fs.Args()
	if len(argv) == 0 {
		fs.Usage()
		return errors.New("which command? For example: tailbee run npm run dev")
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("can't find the command %q; is it installed and spelled right?", argv[0])
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if *name == "" {
		*name = run.Name(run.Project(dir), argv)
	}
	s := runSession(*name, strings.Join(argv, " "), dir)
	s.announce(*quiet)

	cmd := exec.Command(path, argv[1:]...)
	cmd.Args[0] = argv[0]
	cmd.Stdin = os.Stdin
	out := &run.Tee{Out: os.Stdout, Stream: model.StreamStdout, Queue: s.queue}
	errOut := &run.Tee{Out: os.Stderr, Stream: model.StreamStderr, Queue: s.queue}
	cmd.Stdout, cmd.Stderr = out, errOut
	cmd.Env = os.Environ()
	if isTerminal(os.Stdout) && os.Getenv("NO_COLOR") == "" {
		// The command writes to us instead of the terminal: ask it to keep its colours.
		for _, kv := range []string{"FORCE_COLOR=1", "CLICOLOR_FORCE=1"} {
			if k, _, _ := strings.Cut(kv, "="); os.Getenv(k) == "" {
				cmd.Env = append(cmd.Env, kv)
			}
		}
	}
	if os.Getenv("PYTHONUNBUFFERED") == "" {
		cmd.Env = append(cmd.Env, "PYTHONUNBUFFERED=1") // else Python holds lines back when piped
	}

	// Ctrl+C reaches the command by itself (same terminal); we wait for it to finish. A
	// signal sent to us alone is passed on.
	var asked atomic.Bool
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		s.finish(storage.Event{Kind: storage.EventDie, ExitCode: 126, Message: "could not start"})
		return err
	}
	go func() {
		for sig := range sigs {
			asked.Store(true)
			if sig != os.Interrupt || !isTerminal(os.Stdin) {
				_ = cmd.Process.Signal(sig)
			}
		}
	}()
	err = cmd.Wait()
	out.Close()
	errOut.Close()

	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code = ee.ExitCode(); code < 0 { // killed by a signal
			code = 128 + signalOf(ee)
		}
	} else if err != nil {
		code = 1
	}
	ev := storage.Event{Kind: storage.EventDie, ExitCode: code, Message: fmt.Sprintf("exited with code %d", code)}
	if asked.Load() {
		ev.Kind, ev.Message = storage.EventStop, "stopped" // the user's doing, not a crash
	}
	s.finish(ev)
	if n := s.queue.Dropped.Load(); n > 0 && !*quiet {
		note("%d of %d lines were not collected: the output outran Tailbee", n, s.queue.Total.Load())
	}
	if code != 0 && !asked.Load() && s.link != "" && !*quiet {
		note("%s exited with code %d. What happened: %s", s.name, code, s.freshLink())
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

// freshLink makes a new one-time link: the first one may be used or expired by now.
func (s *session) freshLink() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	l, err := s.agent.AskLocal(ctx, "link")
	if err != nil {
		return fleet.LocalHub(localFile()) + s.path("")
	}
	return openURL(fleet.LocalHub(localFile()), l.Code, s.path(""))
}

// runPipe collects what is piped in, and passes it on.
func runPipe(args []string) error {
	fs := flag.NewFlagSet("pipe", flag.ContinueOnError)
	name := fs.String("name", "", "name shown in Tailbee (default: the project's name)")
	quiet := fs.Bool("quiet", false, "don't print Tailbee's own lines")
	if err := fs.Parse(args); err != nil {
		return exitCode(2)
	}
	if isTerminal(os.Stdin) {
		return errors.New("nothing is piped in. For example: my-app 2>&1 | tailbee")
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if *name == "" {
		*name = run.Project(dir)
	}
	s := runSession(*name, "piped output", dir)
	s.announce(*quiet)
	// Ctrl+C stops the program before us in the pipe; its output then ends by itself.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	tee := &run.Tee{Out: os.Stdout, Stream: model.StreamStdout, Queue: s.queue}
	_, err = io.Copy(tee, os.Stdin)
	tee.Close()
	s.finish(storage.Event{Kind: storage.EventStop, Message: "output ended"})
	return err
}

// runFollow follows log files, like tail -f with a memory.
func runFollow(args []string) error {
	fs := flag.NewFlagSet("follow", flag.ContinueOnError)
	name := fs.String("name", "", "name shown in Tailbee (default: from the file's path)")
	quiet := fs.Bool("quiet", false, "don't print the lines here")
	if err := fs.Parse(args); err != nil {
		return exitCode(2)
	}
	if fs.NArg() == 0 {
		return errors.New("which files? For example: tailbee follow 'logs/*.log'")
	}
	found := 0
	for _, g := range fs.Args() {
		m, err := filepath.Glob(g)
		if err != nil {
			return fmt.Errorf("%s: %w", g, err)
		}
		found += len(m)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ag, err := ensureLocal(ctx)
	if err != nil {
		return err
	}
	l, err := ag.AskLocal(ctx, "link")
	if err != nil {
		return err
	}
	note("following %s in Tailbee: %s", plural(found, "file"), openURL(fleet.LocalHub(localFile()), l.Code, "/logs"))
	if found == 0 {
		note("nothing matches yet; files are picked up when they appear")
	}
	c := &files.Collector{Globs: fs.Args(), Name: *name, Host: localName(), Sink: ag}
	if !*quiet {
		var mu sync.Mutex
		c.OnLine = func(name string, line []byte) {
			mu.Lock()
			defer mu.Unlock()
			if found > 1 {
				fmt.Printf("%s │ %s\n", name, line)
			} else {
				fmt.Printf("%s\n", line)
			}
		}
	}
	actx, astop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = ag.Run(actx); close(done) }()
	c.Run(ctx)
	astop()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	return nil
}
