// Package templates mines log templates ("patterns") with the Drain algorithm: lines such as
// "Connection to 10.0.0.4 failed after 812ms" and "Connection to 10.0.0.9 failed after 3ms"
// collapse into "Connection to <IP> failed after <NUM>".
package templates

import (
	"strings"
)

// Mask tokens. They are kept in template text (more readable than a bare wildcard) and are
// treated as variables when matching.
const (
	TokNum  = "<NUM>"
	TokIP   = "<IP>"
	TokUUID = "<UUID>"
	TokHex  = "<HEX>"
	TokTS   = "<TS>"
	TokID   = "<ID>"
	TokAny  = "<*>"
)

const (
	maxTokens   = 48
	maxInputLen = 1024
)

// Tokenize splits a line into whitespace-separated tokens and masks variable parts.
func Tokenize(line string) []string {
	if len(line) > maxInputLen {
		line = line[:maxInputLen]
	}
	fields := strings.Fields(line)
	if len(fields) > maxTokens {
		fields = fields[:maxTokens]
	}
	for i, f := range fields {
		fields[i] = maskToken(f)
	}
	return fields
}

// IsVariable reports whether a template token stands for a variable value.
func IsVariable(tok string) bool {
	return len(tok) > 2 && tok[0] == '<' && tok[len(tok)-1] == '>' && strings.ToUpper(tok) == tok
}

const delims = `[](){}"',;`

// maskToken splits a token at bracket/quote/comma delimiters and masks each piece, so
// "[15/Oct/2026:21:30:43" and "handle(0xc0001a2000," keep their punctuation.
func maskToken(tok string) string {
	if !hasDigit(tok) {
		return tok
	}
	var b strings.Builder
	start := 0
	flush := func(end int) {
		if end > start {
			piece := tok[start:end]
			if hasDigit(piece) {
				piece = maskCore(piece)
			}
			b.WriteString(piece)
		}
	}
	for i := 0; i < len(tok); i++ {
		if strings.IndexByte(delims, tok[i]) >= 0 {
			flush(i)
			b.WriteByte(tok[i])
			start = i + 1
		}
	}
	flush(len(tok))
	return b.String()
}

func maskCore(core string) string {
	// key=value / key:value → mask the value only
	if i := strings.IndexByte(core, '='); i > 0 && i < len(core)-1 {
		return core[:i+1] + maskCore(core[i+1:])
	}
	if !hasDigit(core) {
		return core
	}
	if strings.HasPrefix(core, "HTTP/") {
		return core // protocol versions are not variables
	}
	switch {
	case isIPv4(core):
		return TokIP
	case isNumber(core):
		return TokNum
	case isUUID(core):
		return TokUUID
	case isTimestamp(core):
		return TokTS
	case isHex(core):
		return TokHex
	}
	if strings.Contains(core, "/") {
		// paths/URLs: mask numeric or id-like segments, keep the shape
		segs := strings.Split(core, "/")
		for i, s := range segs {
			if s != "" && hasDigit(s) {
				segs[i] = maskCore(s)
			}
		}
		return strings.Join(segs, "/")
	}
	if i := strings.IndexByte(core, ':'); i > 0 && i < len(core)-1 && !hasDigit(core[:i]) {
		return core[:i+1] + maskCore(core[i+1:])
	}
	return TokID
}

func hasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			return true
		}
	}
	return false
}

// isNumber accepts integers, decimals, signs, thousands separators and common unit suffixes
// (12ms, 1.5s, 300MB, 42%, 0x1f).
func isNumber(s string) bool {
	if strings.HasPrefix(s, "0x") && len(s) > 2 && isHex(s[2:]) {
		return true
	}
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	digits := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.' || s[i] == ',' || s[i] == '_') {
		if s[i] >= '0' && s[i] <= '9' {
			digits++
		}
		i++
	}
	if digits == 0 {
		return false
	}
	switch strings.ToLower(s[i:]) {
	case "", "ms", "s", "m", "h", "us", "µs", "ns", "b", "kb", "mb", "gb", "kib", "mib", "gib", "%", "x", "d":
		return true
	}
	return false
}

func isIPv4(s string) bool {
	if i := strings.LastIndexByte(s, ':'); i > 0 && strings.Count(s, ".") == 3 {
		s = s[:i] // drop :port
	}
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 {
			return false
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return false
			}
		}
	}
	return true
}

func isHexChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isHex(s string) bool {
	if len(s) < 6 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHexChar(s[i]) {
			return false
		}
	}
	return true
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if s[i] != '-' {
				return false
			}
		} else if !isHexChar(s[i]) {
			return false
		}
	}
	return true
}

// isTimestamp recognises dates, times and ISO timestamps (2026-10-15, 21:30:38.277,
// 2026-10-15T21:30:38Z, 15/Oct/2026:21:30:43).
func isTimestamp(s string) bool {
	digits, seps, letters := 0, 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == ':' || c == '-' || c == '/' || c == '.' || c == 'T' || c == 'Z' || c == '+':
			seps++
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			letters++ // month names in access logs ("Oct")
		default:
			return false
		}
	}
	if letters > 3 {
		return false
	}
	return digits >= 4 && seps >= 2 && (strings.Count(s, ":") >= 2 || strings.Count(s, "-") >= 2 || strings.Count(s, "/") >= 2)
}
