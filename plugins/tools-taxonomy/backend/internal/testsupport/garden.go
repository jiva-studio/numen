// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package testsupport

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

const tagsKey = "tags"

// Garden is the notes of one vault with the value of their key tags, and the changes made to them since the feed
// began. Err fails every read of the frontmatter, and Refused fails the write of the note at a path.
type Garden struct {
	Notes   []host.NoteFrontmatter
	Changes []host.FileChange
	FeedID  string
	Err     error
	Refused map[string]error
	Writes  []host.FrontmatterWrite
}

// NewGarden returns the vault with the notes at the paths, each with the value of its key tags; a note with the
// value nil has no key tags. The feed has none of these notes.
func NewGarden(values map[string]any) *Garden {
	g := &Garden{Notes: nil, Changes: nil, FeedID: "feed-1", Err: nil, Refused: map[string]error{}, Writes: nil}
	for _, path := range slices.Sorted(maps.Keys(values)) {
		g.SetTags(path, values[path])
	}
	g.Changes = nil
	return g
}

// SetTags gives the note at the path the value of its key tags, and adds the note when it is new.
func (g *Garden) SetTags(path string, value any) {
	at := g.find(path)
	if at < 0 {
		at = len(g.Notes)
		g.Notes = append(g.Notes, host.NoteFrontmatter{SourceID: int64(at + 1), Path: path, Values: nil})
	}
	g.Notes[at].Values = map[string]any{}
	if value != nil {
		g.Notes[at].Values[tagsKey] = value
	}
	g.record(at, host.EventNoteFrontmatterChanged)
}

func (g *Garden) Remove(path string) {
	at := g.find(path)
	g.record(at, host.EventFileRemoved)
	g.Notes[at].Path = ""
}

func (g *Garden) Move(from, to string) {
	at := g.find(from)
	g.Notes[at].Path = to
	g.record(at, host.EventFileMoved)
}

func (g *Garden) find(path string) int {
	return slices.IndexFunc(g.Notes, func(note host.NoteFrontmatter) bool { return note.Path == path })
}

func (g *Garden) record(at int, event string) {
	note := g.Notes[at]
	g.Changes = append(g.Changes, host.FileChange{
		SourceID: note.SourceID, Path: note.Path, Event: event, Seq: int64(len(g.Changes) + 1), Hash: "", Size: 0, ModifiedAt: 0,
	})
}

// ReadFrontmatter returns the notes at the paths of the query, or every note, in one page.
func (g *Garden) ReadFrontmatter(ctx context.Context, q host.FrontmatterQuery) (host.FrontmatterPage, error) {
	if err := ctx.Err(); err != nil {
		return host.FrontmatterPage{}, err
	}
	notes := slices.DeleteFunc(slices.Clone(g.Notes), func(note host.NoteFrontmatter) bool {
		return note.Path == "" || len(q.Paths) > 0 && !slices.Contains(q.Paths, note.Path)
	})
	return host.FrontmatterPage{Notes: notes, NextPageToken: "", Cursor: host.FileChangeCursor{}}, g.Err
}

// ListFileChanges returns every change after the cursor in one page, and a reset for a cursor of another feed.
func (g *Garden) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	if err := ctx.Err(); err != nil {
		return host.FileChangePage{}, err
	}
	page := host.FileChangePage{
		Changes: nil, Next: host.FileChangeCursor{FeedID: g.FeedID, Seq: int64(len(g.Changes))}, IsReset: q.Since.FeedID != g.FeedID, HasMore: false,
	}
	if !page.IsReset {
		page.Changes = slices.Clone(g.Changes[q.Since.Seq:])
	}
	return page, nil
}

// WriteFrontmatter records the writes, and sets the tags of every note that is not refused.
func (g *Garden) WriteFrontmatter(ctx context.Context, writes []host.FrontmatterWrite) ([]host.FrontmatterResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g.Writes = append(g.Writes, writes...)
	results := make([]host.FrontmatterResult, len(writes))
	for i, one := range writes {
		if results[i].Err = g.Refused[one.Path]; results[i].Err == nil {
			g.SetTags(one.Path, decodeValue(one.Values[tagsKey]))
			results[i].Stat = domain.FileStat{Path: one.Path, Hash: GetHash(one.Values[tagsKey])}
		}
	}
	return results, nil
}

func decodeValue(value any) any {
	list, isList := value.([]string)
	if !isList {
		return value
	}
	decoded := make([]any, len(list))
	for i, one := range list {
		decoded[i] = one
	}
	return decoded
}

// Read returns a file with the frontmatter of the note alone.
func (g *Garden) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.FileStat{}, err
	}
	at := g.find(path)
	if at < 0 {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	value := g.Notes[at].Values[tagsKey]
	return []byte("---\n" + formatTags(value) + "---\n"), domain.FileStat{Path: path, Hash: GetHash(value)}, nil
}

func formatTags(value any) string {
	switch value := value.(type) {
	case string:
		return fmt.Sprintf("%s: %q\n", tagsKey, value)
	case []any:
		lines := make([]string, len(value))
		for i, tag := range value {
			lines[i] = fmt.Sprintf("  - %q\n", tag)
		}
		return tagsKey + ":\n" + strings.Join(lines, "")
	}
	return ""
}

// GetHash returns the hash of a note with the value of the key tags.
func GetHash(value any) string {
	content, err := json.Marshal(value)
	if err != nil {
		return err.Error()
	}
	return domain.HashContent(content)
}
