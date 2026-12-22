// Package notes reads, writes, creates, lists and searches the notes of a vault.
package notes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/fingerprint"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
)

// readMost is the most bytes of prose one read returns.
const readMost = 16000

// NotePart is a part of the prose of a note below its frontmatter, with the title and the fingerprint of the
// note. Offset is the byte offset of Text in the prose, Total the length of the whole prose in bytes, and
// NextOffset the offset of the next part, 0 after the last part.
type NotePart struct {
	Path        string
	Title       string
	Text        string
	Offset      int
	Total       int
	NextOffset  int
	Fingerprint string
}

// WrittenNote is the note a write wrote, its fingerprint after the write and the bytes written.
type WrittenNote struct {
	Path        string
	Fingerprint string
	Bytes       int
}

// Heading is a heading of a note; Line counts from 1 at the first line of the body and Start is the
// byte offset in the body.
type Heading struct {
	Level int
	Text  string
	Line  int
	Start int
}

// UseCase reads and writes the notes of one vault.
type UseCase struct {
	reader   ports.FileReader
	writer   ports.FileWriter
	index    ports.Indexer
	resolver ports.NotePathResolver
}

// New creates a UseCase over the notes of one vault; resolver finds the note an agent names.
func New(reader ports.FileReader, writer ports.FileWriter, index ports.Indexer, resolver ports.NotePathResolver) *UseCase {
	return &UseCase{reader: reader, writer: writer, index: index, resolver: resolver}
}

// Read returns the part of the prose of a note that starts at offset and is at most length bytes long, with
// the title and the fingerprint of the note. A length of zero or less, or above readMost, reads readMost
// bytes, and a negative offset reads from 0. A part starts and ends on a character boundary.
func (u *UseCase) Read(ctx context.Context, name string, offset, length int) (NotePart, error) {
	if strings.TrimSpace(name) == "" {
		return NotePart{}, errors.New("path is required")
	}
	path := u.resolver.Resolve(ctx, name)
	data, stat, err := u.reader.Read(ctx, path)
	if err != nil {
		return NotePart{}, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	parsed := markdown.Parse(stat, data)
	start, end := getPartBounds(parsed.Body, offset, length)
	part := NotePart{
		Path:        path,
		Title:       parsed.Title,
		Text:        parsed.Body[start:end],
		Offset:      start,
		Total:       len(parsed.Body),
		NextOffset:  0,
		Fingerprint: fingerprint.Format(stat),
	}
	if end < len(parsed.Body) {
		part.NextOffset = end
	}
	return part, nil
}

func getPartBounds(body string, offset, length int) (int, int) {
	if length <= 0 || length > readMost {
		length = readMost
	}
	start := min(max(offset, 0), len(body))
	for start < len(body) && !utf8.RuneStart(body[start]) {
		start++
	}
	end := min(start+length, len(body))
	for end > start && end < len(body) && !utf8.RuneStart(body[end]) {
		end--
	}
	if end == start && start < len(body) {
		_, size := utf8.DecodeRuneInString(body[start:])
		end = start + size
	}
	return start, end
}

// Write replaces the prose of an existing note below its frontmatter. The frontmatter is kept byte for
// byte; a text that begins with a frontmatter block is rejected, so that a write never changes the
// frontmatter. text is nil when the caller gave none. A note that does not exist is not created.
func (u *UseCase) Write(ctx context.Context, path string, text *string, token string) (WrittenNote, error) {
	if strings.TrimSpace(path) == "" {
		return WrittenNote{}, errors.New("path is required")
	}
	if !strings.HasSuffix(path, ".md") {
		path += ".md"
	}
	if text == nil {
		return WrittenNote{}, errors.New("text is required")
	}
	if markdown.IsFrontmatterStart(*text) {
		return WrittenNote{}, fmt.Errorf("%s is not written: %w", path, edit.ErrBodyUnwritable)
	}
	var baseline domain.FileStat
	if token != "" {
		parsed, err := fingerprint.Parse(token)
		if err != nil {
			return WrittenNote{}, err
		}
		baseline = parsed
	}
	return u.change(ctx, path, baseline, func(doc *markdown.Document) error { return doc.SetBody(*text) })
}

// Edit replaces the one place oldText occurs in the prose of a note with newText. An oldText that occurs
// nowhere or more than once is rejected with the number of places. The frontmatter is kept byte for byte,
// and a change that makes the prose begin with a frontmatter block is rejected. The note is written against
// the version Edit read, so a note that changes between that read and the write is left alone.
func (u *UseCase) Edit(ctx context.Context, name, oldText, newText string) (WrittenNote, error) {
	if strings.TrimSpace(name) == "" {
		return WrittenNote{}, errors.New("path is required")
	}
	if oldText == "" {
		return WrittenNote{}, errors.New("oldText is required")
	}
	path := u.resolver.Resolve(ctx, name)
	return u.change(ctx, path, domain.FileStat{}, func(doc *markdown.Document) error {
		start, count := findPlaces(doc.Body(), oldText)
		if count != 1 {
			return fmt.Errorf("oldText occurs %d times in the prose; it must occur exactly once", count)
		}
		if err := doc.ReplaceBody(start, start+len(oldText), newText); err != nil {
			return err
		}
		if markdown.IsFrontmatterStart(doc.Body()) {
			return edit.ErrBodyUnwritable
		}
		return nil
	})
}

func (u *UseCase) change(
	ctx context.Context, path string, baseline domain.FileStat, apply func(*markdown.Document) error,
) (WrittenNote, error) {
	data, current, err := u.reader.Read(ctx, path)
	if err != nil {
		return WrittenNote{}, describeReadError(path, err)
	}
	isReadHere := baseline.Hash == ""
	if isReadHere {
		baseline = current
	}
	doc, err := markdown.Open(data)
	if err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be written: %w", path, err)
	}
	if err := apply(doc); err != nil {
		return WrittenNote{}, fmt.Errorf("%s is not written: %w", path, err)
	}
	content := doc.Bytes()
	stat, err := u.writer.Write(ctx, path, content, baseline)
	if errors.Is(err, host.ErrStale) && isReadHere {
		return WrittenNote{}, fmt.Errorf("%s changed while it was written, and is unchanged by this call; call again: %w", path, err)
	}
	if errors.Is(err, host.ErrStale) {
		return WrittenNote{}, fmt.Errorf("%s changed since note_read returned the fingerprint; read it again: %w", path, err)
	}
	if err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be written: %w", path, err)
	}
	if err := u.index.Scan(ctx, []string{path}); err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be indexed: %w", path, err)
	}
	return WrittenNote{Path: path, Fingerprint: fingerprint.Format(stat), Bytes: len(content)}, nil
}

func findPlaces(text, part string) (int, int) {
	first, count := -1, 0
	for from := 0; from <= len(text); {
		at := strings.Index(text[from:], part)
		if at < 0 {
			break
		}
		if first < 0 {
			first = from + at
		}
		count++
		from += at + 1
	}
	return first, count
}

func describeReadError(path string, err error) error {
	if errors.Is(err, host.ErrNotExist) {
		return fmt.Errorf("%s does not exist; note_create creates a note: %w", path, err)
	}
	return fmt.Errorf("%s cannot be read: %w", path, err)
}

// ListHeadings returns the path of the note an agent names and its headings.
func (u *UseCase) ListHeadings(ctx context.Context, name string) (string, []Heading, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil, errors.New("path is required")
	}
	path := u.resolver.Resolve(ctx, name)
	data, stat, err := u.reader.Read(ctx, path)
	if err != nil {
		return "", nil, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	parsed := markdown.Parse(stat, data)
	headings := make([]Heading, 0, len(parsed.Headings))
	for _, heading := range parsed.Headings {
		headings = append(headings, Heading{Level: heading.Level, Text: heading.Text, Line: heading.Line + 1, Start: heading.Offset})
	}
	return path, headings, nil
}
