package ingest

import (
	"testing"
	"time"

	"github.com/kidyoh/tailbee/internal/model"
)

// A source's level is used only when the line doesn't carry its own.
func TestLevelHint(t *testing.T) {
	p := &Pipeline{lastLevel: map[int64]levelMemo{}}
	now := time.Now()
	for _, c := range []struct {
		line string
		hint model.Level
		want model.Level
	}{
		{"cart is empty", model.LevelError, model.LevelError},
		{`{"level":"info","msg":"ok"}`, model.LevelError, model.LevelInfo},
		{"WARN slow query", model.LevelInfo, model.LevelWarn},
		{"plain line", model.LevelUnknown, model.LevelUnknown},
	} {
		if e := p.parse(RawLine{SourceID: 1, TS: now, Line: c.line, Level: c.hint}); e.Level != c.want {
			t.Errorf("%q with hint %v: %v, want %v", c.line, c.hint, e.Level, c.want)
		}
	}
}
