package docker

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// MaxLineBytes bounds a single log line; longer lines are truncated.
const MaxLineBytes = 256 * 1024

// PacedReader limits how often small reads hit the underlying stream. Docker sends each log
// line as its own HTTP chunk, so a chatty container costs one syscall and several goroutine
// wake-ups per line. After a small read we wait until Interval has passed since the previous
// one, letting lines accumulate in the socket buffer. Large reads are never delayed, so
// throughput is unaffected; live latency grows by at most Interval.
type PacedReader struct {
	R        io.Reader
	Interval time.Duration
	Small    int // reads shorter than this are considered small (default 4096)

	last  time.Time
	lastN int
	sleep func(time.Duration)
}

func (p *PacedReader) Read(b []byte) (int, error) {
	small := p.Small
	if small <= 0 {
		small = 4096
	}
	if !p.last.IsZero() && p.lastN < small {
		if wait := p.Interval - time.Since(p.last); wait > 0 {
			if p.sleep != nil {
				p.sleep(wait)
			} else {
				time.Sleep(wait)
			}
		}
	}
	n, err := p.R.Read(b)
	p.last, p.lastN = time.Now(), n
	return n, err
}

// LineFunc receives one complete log line (without trailing newline) and its stream.
type LineFunc func(stream model.Stream, line []byte) error

// ReadMultiplexed splits Docker's multiplexed stdout/stderr stream (8-byte frame headers)
// into lines, reassembling lines that span frames.
func ReadMultiplexed(r io.Reader, fn LineFunc) error {
	br := bufio.NewReaderSize(r, 64*1024)
	var hdr [8]byte
	partial := map[model.Stream][]byte{}
	var payload []byte
	for {
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return flushPartials(partial, fn)
			}
			return err
		}
		var stream model.Stream
		switch hdr[0] {
		case 1:
			stream = model.StreamStdout
		case 2:
			stream = model.StreamStderr
		default:
			stream = model.StreamStdout // stdin (0) or system error (3)
		}
		size := int(binary.BigEndian.Uint32(hdr[4:]))
		if cap(payload) < size {
			payload = make([]byte, size)
		}
		payload = payload[:size]
		if _, err := io.ReadFull(br, payload); err != nil {
			return flushPartials(partial, fn)
		}
		buf := payload
		for len(buf) > 0 {
			i := bytes.IndexByte(buf, '\n')
			if i < 0 {
				partial[stream] = appendBounded(partial[stream], buf)
				break
			}
			line := buf[:i]
			if p := partial[stream]; len(p) > 0 {
				line = appendBounded(p, line)
				partial[stream] = p[:0]
			}
			if err := fn(stream, line); err != nil {
				return err
			}
			buf = buf[i+1:]
		}
	}
}

func flushPartials(partial map[model.Stream][]byte, fn LineFunc) error {
	for s, p := range partial {
		if len(p) > 0 {
			if err := fn(s, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func appendBounded(dst, src []byte) []byte {
	room := MaxLineBytes - len(dst)
	if room <= 0 {
		return dst
	}
	if len(src) > room {
		src = src[:room]
	}
	return append(dst, src...)
}

// ReadRaw splits a TTY (non-multiplexed) stream into lines.
func ReadRaw(r io.Reader, fn LineFunc) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), MaxLineBytes)
	for sc.Scan() {
		if err := fn(model.StreamStdout, bytes.TrimSuffix(sc.Bytes(), []byte{'\r'})); err != nil {
			return err
		}
	}
	return sc.Err()
}

// SplitTimestamp separates the RFC3339Nano prefix Docker adds with timestamps=true.
func SplitTimestamp(line []byte) (time.Time, []byte, bool) {
	sp := bytes.IndexByte(line, ' ')
	if sp < 20 || sp > 40 {
		return time.Time{}, line, false
	}
	ts, err := time.Parse(time.RFC3339Nano, string(line[:sp]))
	if err != nil {
		return time.Time{}, line, false
	}
	return ts, line[sp+1:], true
}
