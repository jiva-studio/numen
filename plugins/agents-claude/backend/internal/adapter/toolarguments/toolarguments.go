// Package toolarguments reads what a tool call is about out of its JSON arguments, for a person who watches the
// call.
package toolarguments

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Codec reads the JSON arguments of a tool call.
type Codec struct{}

// ReadSubject returns what the call with the JSON arguments is about, and the path it works on: the
// path is the first text of "path" or "file", and the subject the first text of "query", "about" or
// "title", else the path. Both are empty where the arguments say neither.
func (Codec) ReadSubject(arguments []byte) (about, path string) {
	var parsed map[string]any
	if json.Unmarshal(arguments, &parsed) != nil {
		return "", ""
	}
	path = readFirstText(parsed, "path", "file")
	about = readFirstText(parsed, "query", "about", "title")
	if about == "" {
		about = path
	}
	return about, path
}

func readFirstText(parsed map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, isText := parsed[key].(string); isText && value != "" {
			return value
		}
	}
	return ""
}

// ReadPartialText returns the text of the field of JSON arguments that are still arriving, as far as it
// has arrived: the value stops at an escape or a character cut off at the end. It is empty where the field
// is absent or holds no text.
func (Codec) ReadPartialText(arguments, field string) string {
	start := strings.Index(arguments, `"`+field+`"`)
	if start < 0 {
		return ""
	}
	rest := strings.TrimLeft(arguments[start+len(field)+2:], " \t\r\n")
	rest, isField := strings.CutPrefix(rest, ":")
	if !isField {
		return ""
	}
	rest, isText := strings.CutPrefix(strings.TrimLeft(rest, " \t\r\n"), `"`)
	if !isText {
		return ""
	}
	end := 0
	for end < len(rest) && rest[end] != '"' {
		if rest[end] == '\\' {
			end++
		}
		end++
	}
	return decodePartialText(rest[:min(end, len(rest))])
}

func decodePartialText(quoted string) string {
	for end := len(quoted); end > 0; end-- {
		if !utf8.ValidString(quoted[:end]) {
			continue
		}
		var text string
		if json.Unmarshal([]byte(`"`+quoted[:end]+`"`), &text) == nil {
			return text
		}
	}
	return ""
}
