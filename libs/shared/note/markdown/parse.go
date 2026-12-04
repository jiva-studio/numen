// Package markdown turns the bytes of a note into the parts the index stores.
// It is pure: no filesystem, no clock, no database.
//
// The permitted additions to markdown are frontmatter and wikilinks. Both are
// read: the annotated records in the frontmatter, and the mentions in prose.
package markdown

import (
	"bytes"
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

// Parse reads one note. It never fails: a file that cannot be understood is
// still readable text, and refusing to index it would hide it from the user.
func Parse(ref domain.FileStat, raw []byte) domain.Note {
	n := domain.Note{FileStat: ref}

	body, fm, fmErr := readFrontmatter(raw)
	n.Frontmatter = fm
	n.FrontmatterErr = fmErr

	n.Body = string(body)
	n.Headings = findHeadings(body)
	n.Title = getTitle(n, ref.Path)
	annotated, problems := getFrontmatterLinks(n.Frontmatter)
	n.Links = mergeLinks(annotated, getBodyLinks(body))

	if id, problem := parseNoteID(n.Frontmatter); problem != "" {
		problems = append(problems, problem)
	} else if id != "" {
		n.ID = id
	}

	noteType, typeProb := parseNoteType(n.Frontmatter)
	n.Type = noteType
	if typeProb != "" {
		problems = append(problems, typeProb)
	}

	n.Problems = problems
	return n
}

func readFrontmatter(raw []byte) ([]byte, map[string]any, string) {
	frontmatter, body, ok := splitFrontmatter(raw)
	// gomutants:disable-next-line BRANCH_IF reason="when ok is false splitFrontmatter returns frontmatter nil and body equal to raw"
	if !ok {
		return raw, nil, ""
	}
	// gomutants:disable-next-line BRANCH_IF,INTEGER_DECREMENT reason="yaml.Unmarshal on whitespace-only bytes leaves parsed nil with no error"
	if len(bytes.TrimSpace(frontmatter)) == 0 {
		return body, nil, ""
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(frontmatter, &parsed); err != nil {
		return body, nil, err.Error()
	}
	return body, parsed, ""
}

func parseNoteID(fm map[string]any) (id string, problem string) {
	raw, present := fm["id"]
	if !present {
		return "", ""
	}
	text, isText := raw.(string)
	if !isText {
		return "", "id is not text"
	}
	if !ulid.IsValid(text) {
		return "", "id " + text + " is not a ULID"
	}
	return text, ""
}

func parseNoteType(fm map[string]any) (domain.NoteType, string) {
	raw, present := fm["type"]
	if !present || raw == nil {
		return domain.TypeNote, ""
	}
	name, isText := raw.(string)
	if !isText {
		return domain.TypeNote, "type is not text"
	}
	if strings.TrimSpace(name) == "" {
		return domain.TypeNote, ""
	}
	return domain.NoteType(name), ""
}

func splitFrontmatter(raw []byte) (frontmatter, body []byte, ok bool) {
	// A byte order mark is stripped for the comparison and kept in the body,
	// because the body is what gets indexed and searched, not what gets parsed.
	rest := bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))

	before, after0, ok := bytes.Cut(rest, []byte{'\n'})
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_INCREMENT reason="at idx 0 rest[:0] is empty and fails isFrontmatterDelimiter on the next line"
	if !ok {
		return nil, raw, false
	}
	if !isFrontmatterDelimiter(before) {
		return nil, raw, false
	}

	after := after0
	fmStart := len(rest) - len(after)
	scan := after
	for {
		lineEnd := bytes.IndexByte(scan, '\n')
		var line, remainder []byte
		var more bool
		if lineEnd >= 0 {
			line = scan[:lineEnd]
			remainder = scan[lineEnd+1:]
			more = true
		} else {
			line = scan
			remainder = nil
			more = false
		}
		if isFrontmatterDelimiter(line) {
			fmEnd := len(rest) - len(scan)
			return rest[fmStart:fmEnd], remainder, true
		}
		if !more {
			// Unterminated block: not frontmatter at all.
			return nil, raw, false
		}
		scan = remainder
	}
}

func isFrontmatterDelimiter(line []byte) bool {
	line = bytes.TrimRight(line, "\r")
	return len(line) == 3 && line[0] == '-' && line[1] == '-' && line[2] == '-'
}

func findHeadings(body []byte) []domain.Heading {
	var out []domain.Heading
	var f Fence
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="at pos == len(body) the slice is empty and skipped by len(text) == 0"
	for line, pos := 0, 0; pos <= len(body); line++ {
		end := len(body)
		if next := bytes.IndexByte(body[pos:], '\n'); next >= 0 {
			end = pos + next
		}
		text := bytes.TrimRight(body[pos:end], "\r")
		// gomutants:disable-next-line EXPRESSION_REMOVE reason="parseHeading rejects any text that does not start with #"
		if f.IsCrossedByBytes(text) || f.IsInside() || len(text) == 0 || text[0] != '#' {
			pos = end + 1
			continue
		}
		if level, headingText, ok := parseHeading(string(text)); ok {
			out = append(out, domain.Heading{Level: level, Text: headingText, Line: line, Offset: pos})
		}
		pos = end + 1
	}
	return out
}

func parseHeading(text string) (level int, heading string, ok bool) {
	n := 0
	for n < len(text) && text[n] == '#' {
		n++
	}
	if n < 1 || n > 6 {
		return 0, "", false
	}
	rest := text[n:]
	// gomutants:disable-next-line INTEGER_INCREMENT reason="a 1-byte rest starting with space or tab trims to empty content on the next line"
	if len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return 0, "", false
	}
	content := strings.TrimLeft(rest, " \t")
	if len(content) == 0 {
		return 0, "", false
	}
	return n, trimClosingMarks(content), true
}

func trimClosingMarks(content string) string {
	text := strings.TrimRight(content, " \t")
	text = strings.TrimRight(text, "#")
	text = strings.TrimRight(text, " \t")
	if text == "" {
		return content[:1]
	}
	return text
}

func getTitle(n domain.Note, notePath string) string {
	if t, ok := n.Frontmatter["title"].(string); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t)
	}
	return strings.TrimSuffix(path.Base(notePath), path.Ext(notePath))
}

// Fence tracks the position of a scan of the body: inside a code fence or
// outside one. It follows the CommonMark rules: a fence is a run of at least three
// backticks or tildes indented by at most three spaces, a backtick fence has no
// backtick in its info string, and a block closes only on a run of its own
// character at least as long as the opening one with only blanks after it.
type Fence struct {
	mark   byte
	length int
}

const (
	minFenceLength = 3
	maxFenceIndent = 3
)

// IsCrossedBy follows one line, and reports whether that line opens or closes the
// fence.
func (f *Fence) IsCrossedBy(line string) bool { return updateFence(f, line) }

// IsCrossedByBytes follows one line, and reports whether that line opens or closes the
// fence.
func (f *Fence) IsCrossedByBytes(line []byte) bool { return updateFence(f, line) }

// IsInside reports whether the scan is inside a fence.
func (f *Fence) IsInside() bool { return f.mark != 0 }

func updateFence[T string | []byte](f *Fence, line T) bool {
	mark, length, info, ok := readFence(line)
	switch {
	case !ok:
		return false
	case f.mark == 0:
		f.mark, f.length = mark, length
		return true
	case mark != f.mark || length < f.length || !isBlank(info):
		return false
	}
	f.mark, f.length = 0, 0
	return true
}

func readFence[T string | []byte](line T) (mark byte, length int, info T, ok bool) {
	start := 0
	for start < len(line) && line[start] == ' ' {
		start++
	}
	if start > maxFenceIndent || start == len(line) || (line[start] != '`' && line[start] != '~') {
		return 0, 0, info, false
	}
	mark = line[start]
	end := start
	for end < len(line) && line[end] == mark {
		end++
	}
	info = line[end:]
	if end-start < minFenceLength || (mark == '`' && hasByte(info, '`')) {
		return 0, 0, info, false
	}
	return mark, end - start, info, true
}

func hasByte[T string | []byte](s T, b byte) bool {
	for i := range len(s) {
		if s[i] == b {
			return true
		}
	}
	return false
}

func isBlank[T string | []byte](s T) bool {
	for i := range len(s) {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' {
			return false
		}
	}
	return true
}
