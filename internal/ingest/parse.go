package ingest

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/kidyoh/tailbee/internal/model"
)

const (
	maxFields      = 64
	maxFieldDepth  = 4
	maxFieldValue  = 512
	levelScanWidth = 160
)

// Parsed is the result of parsing a single raw line.
type Parsed struct {
	Plain     string
	Level     model.Level
	Fields    map[string]string
	RequestID string
	// JSON reports that the raw line is a JSON object (Fields came from it).
	JSON bool
}

// Parse extracts structure from a raw log line: ANSI-stripped text, JSON or logfmt fields,
// the log level and a request/trace correlation ID.
func Parse(raw string) Parsed {
	p := Parsed{Plain: StripANSI(raw)}
	trimmed := strings.TrimSpace(p.Plain)

	if len(trimmed) > 1 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' {
		p.Fields = parseJSONFields(trimmed)
		p.JSON = p.Fields != nil && len(p.Plain) == len(raw) // no ANSI escapes in the raw line
	} else if strings.Contains(trimmed, "=") {
		if f := parseLogfmt(trimmed); len(f) >= 2 {
			p.Fields = f
		}
	}

	if p.Fields != nil {
		p.Level = levelFromFields(p.Fields)
		p.RequestID = requestIDFromFields(p.Fields)
	}
	if p.Level == model.LevelUnknown {
		p.Level = DetectLevel(p.Plain)
	}
	if p.Level == model.LevelUnknown {
		p.Level = accessLogLevel(p.Plain)
	}
	if p.RequestID == "" {
		p.RequestID = requestIDFromText(p.Plain)
	}
	return p
}

// JSONFields flattens a JSON object line into dotted keys, as Parse does. Returns nil if s is
// not a JSON object.
func JSONFields(s string) map[string]string { return parseJSONFields(strings.TrimSpace(s)) }

func parseJSONFields(s string) map[string]string {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil
	}
	out := make(map[string]string, len(obj))
	flatten(out, "", obj, 0)
	return out
}

func flatten(out map[string]string, prefix string, v map[string]any, depth int) {
	for k, val := range v {
		if len(out) >= maxFields {
			return
		}
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch t := val.(type) {
		case map[string]any:
			if depth+1 < maxFieldDepth {
				flatten(out, key, t, depth+1)
			} else {
				out[key] = truncate(mustJSON(t))
			}
		case string:
			out[key] = truncate(t)
		case json.Number:
			out[key] = t.String()
		case bool:
			out[key] = strconv.FormatBool(t)
		case nil:
			out[key] = "null"
		default:
			out[key] = truncate(mustJSON(t))
		}
	}
}

func mustJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimRight(buf.String(), "\n")
}

func truncate(s string) string {
	if len(s) > maxFieldValue {
		return s[:maxFieldValue]
	}
	return s
}

// parseLogfmt parses `key=value key2="quoted value"` pairs. Tokens without '=' are ignored.
func parseLogfmt(s string) map[string]string {
	var out map[string]string
	i := 0
	for i < len(s) && len(out) < maxFields {
		for i < len(s) && s[i] == ' ' {
			i++
		}
		ks := i
		for i < len(s) && s[i] != '=' && s[i] != ' ' && s[i] != '"' {
			i++
		}
		key := s[ks:i]
		if i >= len(s) || s[i] != '=' || key == "" {
			// bare word: skip to next space
			for i < len(s) && s[i] != ' ' {
				i++
			}
			continue
		}
		i++ // '='
		var val string
		if i < len(s) && s[i] == '"' {
			i++
			var b strings.Builder
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				b.WriteByte(s[i])
				i++
			}
			i++ // closing quote
			val = b.String()
		} else {
			vs := i
			for i < len(s) && s[i] != ' ' {
				i++
			}
			val = s[vs:i]
		}
		if out == nil {
			out = make(map[string]string, 8)
		}
		out[key] = truncate(val)
	}
	return out
}

var levelKeys = []string{"level", "lvl", "severity", "log.level", "levelname", "loglevel", "log_level", "@l", "severity_text", "status_level"}

func levelFromFields(f map[string]string) model.Level {
	for _, k := range levelKeys {
		v, ok := f[k]
		if !ok {
			continue
		}
		if l, ok := model.ParseLevel(v); ok && l != model.LevelUnknown {
			return l
		}
		// pino / bunyan numeric levels
		if n, err := strconv.Atoi(v); err == nil {
			switch {
			case n >= 60:
				return model.LevelFatal
			case n >= 50:
				return model.LevelError
			case n >= 40:
				return model.LevelWarn
			case n >= 30:
				return model.LevelInfo
			case n >= 20:
				return model.LevelDebug
			case n >= 10:
				return model.LevelTrace
			}
		}
	}
	return model.LevelUnknown
}

var levelWords = map[string]model.Level{
	// logrus abbreviates to four letters on a TTY (DEBU, ERRO, FATA, ...).
	"TRACE": model.LevelTrace, "TRC": model.LevelTrace, "TRAC": model.LevelTrace,
	"DEBUG": model.LevelDebug, "DBG": model.LevelDebug, "DEBU": model.LevelDebug,
	"INFO": model.LevelInfo, "INF": model.LevelInfo, "NOTICE": model.LevelInfo, "LOG": model.LevelInfo,
	"WARN": model.LevelWarn, "WARNING": model.LevelWarn, "WRN": model.LevelWarn,
	"ERROR": model.LevelError, "ERR": model.LevelError, "ERRO": model.LevelError, "CRIT": model.LevelError, "CRITICAL": model.LevelError, "SEVERE": model.LevelError,
	"FATAL": model.LevelFatal, "FATA": model.LevelFatal, "PANIC": model.LevelFatal, "PANI": model.LevelFatal, "EMERG": model.LevelFatal, "FTL": model.LevelFatal,
}

// DetectLevel guesses a level from free text. It looks at the beginning of the line for
// upper-case level words ("ERROR", "[WARN]"), lower-case words in explicit positions
// ("error:", "[error]", "level=error"), klog prefixes ("E1015 ...") and Go panics.
func DetectLevel(plain string) model.Level {
	s := plain
	if len(s) > levelScanWidth {
		s = s[:levelScanWidth]
	}
	if strings.HasPrefix(s, "panic:") || strings.HasPrefix(s, "fatal error:") {
		return model.LevelFatal
	}
	if l := crashLevel(plain); l != model.LevelUnknown {
		return l
	}
	// klog: Lmmdd hh:mm:ss.uuuuuu
	if len(s) > 6 && strings.ContainsRune("IWEF", rune(s[0])) && isDigits(s[1:5]) && s[5] == ' ' {
		switch s[0] {
		case 'I':
			return model.LevelInfo
		case 'W':
			return model.LevelWarn
		case 'E':
			return model.LevelError
		case 'F':
			return model.LevelFatal
		}
	}

	i := 0
	for i < len(s) {
		for i < len(s) && !isWordByte(s[i]) {
			i++
		}
		start := i
		for i < len(s) && isWordByte(s[i]) {
			i++
		}
		if start == i {
			break
		}
		word := s[start:i]
		if len(word) < 3 || len(word) > 8 {
			continue
		}
		if isUpper(word) {
			if l, ok := levelWords[word]; ok {
				return l
			}
			continue
		}
		// lower/mixed case words only count when clearly delimited as a level marker.
		before := byte(' ')
		if start > 0 {
			before = s[start-1]
		}
		after := byte(' ')
		if i < len(s) {
			after = s[i]
		}
		marked := (before == '[' && after == ']') || after == ':' || before == '=' || (before == '<' && after == '>')
		if marked {
			if l, ok := levelWords[strings.ToUpper(word)]; ok {
				return l
			}
		}
	}
	return model.LevelUnknown
}

// uncaught matches an exception printed on its own: "TypeError: x is undefined",
// "Uncaught Error [ERR_X]: ...", "java.lang.IllegalStateException", "ValueError: ...".
var uncaught = regexp.MustCompile(`^(?:Uncaught |Unhandled |Caused by: )*(?:[A-Za-z_][\w$]*(?:\.|::))*[A-Z]\w*(?:Error|Exception)(?::| \[[A-Z_]+\]|$)`)

// crashLevel recognises what language runtimes print when a program fails without logging
// it: such output has no level word, yet it is the line people look for.
func crashLevel(s string) model.Level {
	switch {
	case strings.HasPrefix(s, "thread '") && strings.Contains(s, " panicked at"): // Rust
		return model.LevelFatal
	case strings.HasPrefix(s, "Traceback (most recent call last)"), strings.HasPrefix(s, "Exception in thread "),
		strings.HasPrefix(s, "UnhandledPromiseRejection"), strings.HasPrefix(s, "npm error "), strings.HasPrefix(s, "npm ERR!"):
		return model.LevelError
	case strings.HasSuffix(s, "Error)") && strings.Contains(s, ":in "): // Ruby
		return model.LevelError
	case (strings.Contains(s, "Error") || strings.Contains(s, "Exception")) && uncaught.MatchString(s):
		return model.LevelError
	}
	return model.LevelUnknown
}

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isUpper(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

// RequestIDKeys are field names recognised as request/trace correlation identifiers.
var RequestIDKeys = []string{
	"request_id", "requestId", "requestID", "req_id", "reqId", "x-request-id", "x_request_id",
	"trace_id", "traceId", "traceID", "correlation_id", "correlationId", "http.request_id",
}

func requestIDFromFields(f map[string]string) string {
	for _, k := range RequestIDKeys {
		if v := f[k]; v != "" && len(v) <= 128 {
			return v
		}
	}
	return ""
}

var requestIDRe = regexp.MustCompile(`(?i)\b(?:x-request-id|request[_-]?id|req[_-]?id|trace[_-]?id|correlation[_-]?id)["']?\s*[=:]\s*["']?([A-Za-z0-9][A-Za-z0-9._:\-]{5,127})`)

func requestIDFromText(plain string) string {
	if !strings.Contains(plain, "id") && !strings.Contains(plain, "Id") && !strings.Contains(plain, "ID") {
		return ""
	}
	if m := requestIDRe.FindStringSubmatch(plain); m != nil {
		return m[1]
	}
	return ""
}

// accessLogLevel derives a level from the status code of a combined/common access log line
// (`"GET /path HTTP/1.1" 502 ...`): 5xx is an error, 4xx a warning, anything else info.
func accessLogLevel(plain string) model.Level {
	i := strings.Index(plain, " HTTP/")
	if i < 0 {
		return model.LevelUnknown
	}
	rest := plain[i+6:]
	q := strings.IndexByte(rest, '"')
	if q < 0 || q > 4 || len(rest) < q+5 || rest[q+1] != ' ' {
		return model.LevelUnknown
	}
	code := rest[q+2 : q+5]
	if !isDigits(code) {
		return model.LevelUnknown
	}
	switch code[0] {
	case '5':
		return model.LevelError
	case '4':
		return model.LevelWarn
	}
	return model.LevelInfo
}
