package model

import (
	"encoding/json"
	"testing"
)

func TestFieldsJSONRoundTrip(t *testing.T) {
	in := map[string]string{
		"msg": `say "hi"\n`, "path": `C:\tmp`, "ctl": "a\x01b\tc\nd", "unicode": "café ✓", "empty": "",
	}
	e := Entry{Fields: in}
	var out map[string]string
	if err := json.Unmarshal([]byte(e.FieldsJSON()), &out); err != nil {
		t.Fatalf("invalid JSON %q: %v", e.FieldsJSON(), err)
	}
	for k, v := range in {
		if out[k] != v {
			t.Errorf("%s: got %q want %q", k, out[k], v)
		}
	}
	if (&Entry{}).FieldsJSON() != "" {
		t.Error("empty fields should encode to empty string")
	}
}

func TestParseLevel(t *testing.T) {
	for in, want := range map[string]Level{"WARNING": LevelWarn, "err": LevelError, "Panic": LevelFatal, "": LevelUnknown} {
		if got, ok := ParseLevel(in); !ok || got != want {
			t.Errorf("ParseLevel(%q) = %v %v", in, got, ok)
		}
	}
	if _, ok := ParseLevel("loud"); ok {
		t.Error("expected unknown level to fail")
	}
}
