// Package claudecli holds what every `claude -p --output-format json` caller shares: the command
// line and reading its envelope.
package claudecli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// NoToolsArgs are the flags of a call that may only answer with text.
var NoToolsArgs = []string{"-p", "--output-format", "json", "--tools", "", "--no-session-persistence"}

// ReadOnlyArgs are the flags of a call that may only use the Read tool.
var ReadOnlyArgs = []string{"-p", "--output-format", "json", "--tools", "Read", "--allowedTools", "Read", "--no-session-persistence"}

// ParseEnvelope unwraps `claude -p --output-format json` output. Output also carries stderr
// (Node warnings), so the first JSON object that decodes as an envelope wins and anything around
// it is ignored.
func ParseEnvelope(stdout []byte) (string, error) {
	type envelope struct {
		Type    string  `json:"type"`
		IsError bool    `json:"is_error"`
		Result  *string `json:"result"`
	}
	s := string(stdout)
	var lastErr error
	for i := strings.IndexByte(s, '{'); i >= 0; {
		var env envelope
		err := json.NewDecoder(strings.NewReader(s[i:])).Decode(&env)
		if err == nil && env.Result != nil {
			if env.IsError {
				return "", fmt.Errorf("Claude báo lỗi: %s", *env.Result)
			}
			return *env.Result, nil
		}
		if err != nil {
			lastErr = err
		}
		next := strings.IndexByte(s[i+1:], '{')
		if next < 0 {
			break
		}
		i += next + 1
	}
	if lastErr == nil {
		lastErr = errors.New("không có JSON")
	}
	return "", fmt.Errorf("Claude trả về dữ liệu không đọc được: %w", lastErr)
}

// JSONObject cuts the one JSON object out of a reply (plain, fenced, or surrounded by prose).
func JSONObject(text string) (string, error) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "```"); i >= 0 {
		rest := t[i+3:]
		if nl := strings.Index(rest, "\n"); nl >= 0 {
			rest = rest[nl+1:]
		}
		if j := strings.LastIndex(rest, "```"); j >= 0 {
			rest = rest[:j]
		}
		t = strings.TrimSpace(rest)
	}
	start, end := strings.Index(t, "{"), strings.LastIndex(t, "}")
	if start < 0 || end <= start {
		return "", errors.New("Claude không trả về JSON")
	}
	return t[start : end+1], nil
}

// LastLine is the last non-empty line of s (for short error messages).
func LastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
