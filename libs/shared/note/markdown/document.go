package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// ErrUnreadable is returned when opening a note whose frontmatter is not YAML.
// Such a note is never written.
var ErrUnreadable = errors.New("the frontmatter of this note cannot be read")

// ErrBodyUnwritable is a body that opens with the frontmatter delimiter. It is
// a whole note passed as prose, for example by a caller that read a file,
// changed it, and returned all of it. Writing it would nest a second
// frontmatter block in the note, and the block parsed as the note's frontmatter
// would be the wrong one.
var ErrBodyUnwritable = errors.New(
	"a body is the prose below the frontmatter, and this one begins with a frontmatter block; " +
		"send what note_read gave you, or use the link tools to change the frontmatter")

// IsFrontmatterStart reports whether text begins a frontmatter block. A byte
// order mark before the delimiter is ignored and is not part of the prose.
func IsFrontmatterStart(text string) bool {
	opening := strings.TrimPrefix(text, "\ufeff")
	return strings.HasPrefix(opening, "---\n") || strings.HasPrefix(opening, "---\r\n")
}

// Document is a note held open for changing: its frontmatter, its links and its
// prose, each changed through its own part, and every other part left as the
// bytes it arrived as.
//
// The frontmatter is user-authored: key order, comments, quoting and line
// endings are preserved. A change is a splice: the span of one key is
// replaced, and the rest of the file is never rewritten.
type Document struct {
	bom   []byte
	front *yamlBlock
	body  []byte
}

// OpenBody holds prose alone open for changing. There is no frontmatter to
// read, so the whole of it is body, and the line ending is the prose's own.
func OpenBody(body []byte) *Document {
	return &Document{front: &yamlBlock{eol: detectLineEnding(body)}, body: body}
}

// Open reads a note for changing.
func Open(raw []byte) (*Document, error) {
	d := &Document{front: &yamlBlock{eol: detectLineEnding(raw)}}

	rest := raw
	if after, found := bytes.CutPrefix(rest, []byte("\xef\xbb\xbf")); found {
		d.bom, rest = []byte("\xef\xbb\xbf"), after
	}

	first, _, found := bytes.Cut(rest, []byte("\n"))
	if !found || strings.TrimRight(string(first), "\r") != "---" {
		d.body = rest
		return d, nil
	}

	from := len(first) + 1
	for offset := from; offset < len(rest); {
		line, next := rest[offset:], len(rest)
		if end := bytes.IndexByte(rest[offset:], '\n'); end >= 0 {
			line, next = rest[offset:offset+end], offset+end+1
		}
		if strings.TrimRight(string(line), "\r") == "---" {
			d.front.open = rest[:from]
			d.front.text = rest[from:offset]
			d.front.closeDelimiter = rest[offset:next]
			d.body = rest[next:]
			if _, err := d.front.readMapping(); err != nil {
				return nil, err
			}
			return d, nil
		}
		offset = next
	}

	// A file that opens with the delimiter and never closes it has an incomplete
	// frontmatter block. The whole file is kept as the body, and body writes are
	// rejected, because a write would replace the incomplete block together with
	// the prose.
	d.body = rest
	d.front.isUnterminated = true
	return d, nil
}

// Create returns the bytes of a new note: frontmatter with the given
// identifier, followed by the initial body.
func Create(identifier, body string) []byte {
	var out bytes.Buffer
	out.WriteString("---\nid: ")
	out.WriteString(identifier)
	out.WriteString("\n---\n")
	out.WriteString(body)
	if body != "" && !strings.HasSuffix(body, "\n") {
		out.WriteString("\n")
	}
	return out.Bytes()
}

// Bytes returns the current content of the note.
func (d *Document) Bytes() []byte {
	// gomutants:disable-next-line ARITHMETIC_BASE reason="make capacity hint does not alter the appended slice contents"
	out := make([]byte, 0, len(d.bom)+len(d.front.open)+len(d.front.text)+len(d.front.closeDelimiter)+len(d.body))
	out = append(out, d.bom...)
	out = append(out, d.front.open...)
	out = append(out, d.front.text...)
	out = append(out, d.front.closeDelimiter...)
	return append(out, d.body...)
}

// Frontmatter returns the top-level keys of the note, which a write changes in
// this document.
func (d *Document) Frontmatter() *Frontmatter { return &Frontmatter{front: d.front} }

// Links returns the `links:` block of the note, which a write changes in this
// document.
func (d *Document) Links() *LinkBlock { return &LinkBlock{front: d.front} }

// Body is the prose below the frontmatter.
func (d *Document) Body() string { return string(d.body) }

// SetBody replaces the prose and leaves the frontmatter alone. The prose is
// written with the file's own line ending, and ends with one.
//
// A note whose frontmatter block is never closed holds no prose to replace —
// is left as it is.
func (d *Document) SetBody(body string) error {
	if d.front.isUnterminated {
		return ErrUnterminated
	}
	text := Normalize(body)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if d.front.eol == "\r\n" {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	d.body = []byte(text)
	return nil
}

// ReplaceBody replaces one run of the prose, addressed by byte offsets into the
// body as returned by Body. Every byte outside the run is unchanged, and the
// replacement text uses the file's own line ending.
func (d *Document) ReplaceBody(start, end int, text string) error {
	if d.front.isUnterminated {
		return ErrUnterminated
	}
	if start < 0 || end < start || end > len(d.body) {
		return fmt.Errorf("splice %d:%d is outside a body of %d bytes", start, end, len(d.body))
	}

	content := Normalize(text)
	if d.front.eol == "\r\n" {
		content = strings.ReplaceAll(content, "\n", "\r\n")
	}

	// gomutants:disable-next-line ARITHMETIC_BASE,INVERT_NEGATIVES reason="make capacity hint does not alter the appended slice contents"
	body := make([]byte, 0, len(d.body)-(end-start)+len(content))
	body = append(body, d.body[:start]...)
	body = append(body, content...)
	d.body = append(body, d.body[end:]...)
	return nil
}
