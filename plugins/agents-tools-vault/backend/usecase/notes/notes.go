// Package notes reads, writes, lists and searches the notes of a vault.
package notes

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/fingerprint"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
)

// Note is a note with its title, its prose below the frontmatter, its frontmatter and its fingerprint.
type Note struct {
	Path        string
	Title       string
	Body        string
	Fingerprint string
	Frontmatter map[string]any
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

// Read returns a note with its title, body, frontmatter and fingerprint.
func (u *UseCase) Read(ctx context.Context, name string) (Note, error) {
	if strings.TrimSpace(name) == "" {
		return Note{}, errors.New("path is required")
	}
	path := u.resolver.Resolve(ctx, name)
	data, stat, err := u.reader.Read(ctx, path)
	if err != nil {
		return Note{}, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	parsed := markdown.Parse(stat, data)
	return Note{
		Path:        path,
		Title:       parsed.Title,
		Body:        parsed.Body,
		Fingerprint: fingerprint.Format(stat),
		Frontmatter: parsed.Frontmatter,
	}, nil
}

// Write replaces the prose of a note below its frontmatter, or creates the note when it does not
// exist and no fingerprint is given. The frontmatter is kept byte for byte; a text that begins with a
// frontmatter block is rejected, so that a write never changes the frontmatter. text is nil when the
// caller gave none.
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
	stat, size, err := u.save(ctx, path, *text, token)
	if err != nil {
		return WrittenNote{}, err
	}
	if err := u.index.Scan(ctx, []string{path}); err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be indexed: %w", path, err)
	}
	return WrittenNote{Path: path, Fingerprint: fingerprint.Format(stat), Bytes: size}, nil
}

func (u *UseCase) save(ctx context.Context, path, body, token string) (domain.FileStat, int, error) {
	var baseline domain.FileStat
	if token != "" {
		parsed, err := fingerprint.Parse(token)
		if err != nil {
			return domain.FileStat{}, 0, err
		}
		baseline = parsed
	}
	data, current, err := u.reader.Read(ctx, path)
	if errors.Is(err, host.ErrNotExist) && token == "" {
		return u.create(ctx, path, body)
	}
	if err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	if token == "" {
		baseline = current
	}
	content, err := replaceBody(data, body)
	if err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be written: %w", path, err)
	}
	stat, err := u.writer.Write(ctx, path, content, baseline)
	if errors.Is(err, host.ErrStale) {
		return domain.FileStat{}, 0, fmt.Errorf("%s changed since note_read returned the fingerprint; read it again: %w", path, err)
	}
	if errors.Is(err, host.ErrNotExist) && token == "" {
		return u.create(ctx, path, body)
	}
	if err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be written: %w", path, err)
	}
	return stat, len(content), nil
}

// replaceBody returns the note in data with its prose replaced by body and its frontmatter unchanged.
func replaceBody(data []byte, body string) ([]byte, error) {
	doc, err := markdown.Open(data)
	if err != nil {
		return nil, err
	}
	if err := doc.SetBody(body); err != nil {
		return nil, err
	}
	return doc.Bytes(), nil
}

func (u *UseCase) create(ctx context.Context, path, body string) (domain.FileStat, int, error) {
	content, err := replaceBody(nil, body)
	if err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be created: %w", path, err)
	}
	if err := u.writer.Create(ctx, path, content); err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be created: %w", path, err)
	}
	stat, err := u.reader.StatFile(ctx, path)
	if err != nil {
		return domain.FileStat{}, 0, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	return stat, len(content), nil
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
