package testsupport

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
)

// Feed holds the events of one vault and the plugin's cursor.
type Feed struct {
	ID      string
	Events  []string
	Folder  *Folder
	ReadErr error
}

func NewFeed(folder *Folder) *Feed {
	return &Feed{ID: "first", Events: nil, Folder: folder, ReadErr: nil}
}

func (f *Feed) Source() changes.Source {
	return changes.Source{Feed: f, Store: f.Folder, CursorFile: "calibration.cursor"}
}

func (f *Feed) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	if err := ctx.Err(); err != nil {
		return host.FileChangePage{}, err
	}
	if f.ReadErr != nil {
		return host.FileChangePage{}, f.ReadErr
	}
	page := host.FileChangePage{Next: host.FileChangeCursor{FeedID: f.ID, Seq: int64(len(f.Events))}}
	if q.Since.FeedID != f.ID {
		page.IsReset = true
		return page, nil
	}
	for i, event := range f.Events {
		seq := int64(i + 1)
		if seq <= q.Since.Seq || !slices.Contains(q.Events, event) {
			continue
		}
		page.Changes = append(page.Changes, host.FileChange{Event: event, Seq: seq, SourceID: seq})
		if q.Limit > 0 && len(page.Changes) == q.Limit {
			page.Next.Seq, page.HasMore = seq, seq < int64(len(f.Events))
			break
		}
	}
	return page, nil
}
