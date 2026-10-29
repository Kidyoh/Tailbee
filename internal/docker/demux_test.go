package docker

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

func frame(stream byte, payload string) []byte {
	b := make([]byte, 8+len(payload))
	b[0] = stream
	binary.BigEndian.PutUint32(b[4:], uint32(len(payload)))
	copy(b[8:], payload)
	return b
}

type got struct {
	stream model.Stream
	line   string
}

func collect(t *testing.T, read func(LineFunc) error) []got {
	t.Helper()
	var out []got
	if err := read(func(s model.Stream, l []byte) error {
		out = append(out, got{s, string(l)})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadMultiplexed(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(frame(1, "hello\nwor"))
	buf.Write(frame(2, "oops\n"))
	buf.Write(frame(1, "ld\nlast-no-newline"))
	lines := collect(t, func(fn LineFunc) error { return ReadMultiplexed(&buf, fn) })
	want := []got{
		{model.StreamStdout, "hello"},
		{model.StreamStderr, "oops"},
		{model.StreamStdout, "world"},
		{model.StreamStdout, "last-no-newline"},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %v, want %v", i, lines[i], want[i])
		}
	}
}

func TestReadMultiplexedTruncatesHugeLines(t *testing.T) {
	var buf bytes.Buffer
	big := strings.Repeat("x", 100*1024)
	for i := 0; i < 4; i++ {
		buf.Write(frame(1, big))
	}
	buf.Write(frame(1, "\nnext\n"))
	lines := collect(t, func(fn LineFunc) error { return ReadMultiplexed(&buf, fn) })
	if len(lines) != 2 || len(lines[0].line) != MaxLineBytes || lines[1].line != "next" {
		t.Fatalf("got %d lines, first len %d", len(lines), len(lines[0].line))
	}
}

func TestReadRaw(t *testing.T) {
	lines := collect(t, func(fn LineFunc) error { return ReadRaw(strings.NewReader("a\r\nb\nc"), fn) })
	if len(lines) != 3 || lines[0].line != "a" || lines[2].line != "c" {
		t.Fatalf("got %v", lines)
	}
}

func TestSplitTimestamp(t *testing.T) {
	ts, rest, ok := SplitTimestamp([]byte("2026-10-15T20:14:29.450259285Z GET /health 200"))
	if !ok || string(rest) != "GET /health 200" || !ts.Equal(time.Date(2026, 10, 15, 20, 14, 29, 450259285, time.UTC)) {
		t.Fatalf("got %v %q %v", ts, rest, ok)
	}
	if _, _, ok := SplitTimestamp([]byte("no timestamp here")); ok {
		t.Fatal("expected no timestamp")
	}
}

type chunkReader struct{ chunks [][]byte }

func (c *chunkReader) Read(b []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(b, c.chunks[0])
	c.chunks = c.chunks[1:]
	return n, nil
}

func TestPacedReaderOnlyDelaysSmallReads(t *testing.T) {
	var slept []time.Duration
	p := &PacedReader{
		R:        &chunkReader{chunks: [][]byte{[]byte("a"), []byte("b"), bytes.Repeat([]byte("x"), 8192), []byte("c")}},
		Interval: 25 * time.Millisecond,
		sleep:    func(d time.Duration) { slept = append(slept, d) },
	}
	buf := make([]byte, 16384)
	for {
		if _, err := p.Read(buf); err != nil {
			break
		}
	}
	// first read: no wait; after "a": wait; after "b": wait; after the 8KB read: no wait;
	// after "c": wait before hitting EOF.
	if len(slept) != 3 {
		t.Fatalf("slept %d times: %v", len(slept), slept)
	}
	for _, d := range slept {
		if d <= 0 || d > 25*time.Millisecond {
			t.Fatalf("bad sleep %v", d)
		}
	}
}
