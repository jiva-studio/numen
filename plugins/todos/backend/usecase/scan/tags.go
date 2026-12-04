package scan

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/index"
)

const (
	tagsKey       = "tags"
	readPathLimit = 1000
)

// tagReader reads the tags of the notes from their frontmatter into the index.
type tagReader struct {
	front ports.Frontmatter
	store *index.Index
}

func (r *tagReader) refresh(ctx context.Context, paths []string) (bool, error) {
	changed := false
	for part := range slices.Chunk(slices.Compact(slices.Sorted(slices.Values(paths))), readPathLimit) {
		found, err := r.readTags(ctx, part)
		if err != nil {
			return false, err
		}
		changed = r.store.ReplaceTags(part, found) || changed
	}
	return changed, nil
}

func (r *tagReader) refreshAll(ctx context.Context) (bool, error) {
	found, err := r.readTags(ctx, nil)
	if err != nil {
		return false, err
	}
	entries := r.store.ListEntries()
	paths := make([]string, 0, len(entries))
	for path := range entries {
		paths = append(paths, path)
	}
	return r.store.ReplaceTags(paths, found), nil
}

func (r *tagReader) readTags(ctx context.Context, paths []string) (map[string][]string, error) {
	found := map[string][]string{}
	query := host.FrontmatterQuery{Paths: paths, Keys: []string{tagsKey}}
	for {
		page, err := r.front.ReadFrontmatter(ctx, query)
		if err != nil {
			return nil, err
		}
		for _, note := range page.Notes {
			if tags := parseTags(note.Values[tagsKey]); len(tags) > 0 {
				found[note.Path] = tags
			}
		}
		if page.NextPageToken == "" {
			return found, nil
		}
		query.PageToken = page.NextPageToken
	}
}

func parseTags(value any) []string {
	var raw []string
	if items, isList := value.([]any); isList {
		for _, item := range items {
			if text, isText := readTagText(item); isText {
				raw = append(raw, text)
			}
		}
	} else if text, isText := readTagText(value); isText {
		raw = append(raw, text)
	}
	var tags []string
	seen := map[string]bool{}
	for _, one := range raw {
		tag := cleanTag(one)
		key := strings.ToLower(tag)
		if tag != "" && !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

func cleanTag(tag string) string {
	var segments []string
	for segment := range strings.SplitSeq(strings.TrimPrefix(strings.TrimSpace(tag), "#"), "/") {
		if segment = strings.TrimSpace(segment); segment != "" {
			segments = append(segments, segment)
		}
	}
	return strings.Join(segments, "/")
}

func readTagText(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case int:
		return strconv.Itoa(v), true
	}
	return "", false
}
