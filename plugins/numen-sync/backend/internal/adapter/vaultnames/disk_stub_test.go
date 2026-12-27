package vaultnames_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// diskStub is a map of files by their exact names, a name of another form is another file. A test gives its feed
// with a scriptedFeed. createErr is the error of Create and of PlaceFile, and targets are the names they were given.
type diskStub struct {
	files     map[string]string
	createErr error
	targets   []string
}

func newDiskStub(files map[string]string) *diskStub { return &diskStub{files: files} }

func (d *diskStub) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	_, stat, err := d.Read(ctx, path)
	return stat, err
}

func (d *diskStub) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.FileStat{}, err
	}
	content, isThere := d.files[path]
	if !isThere {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(content), domain.FileStat{Path: path}, nil
}

func (d *diskStub) Write(ctx context.Context, path string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	stat, err := d.StatFile(ctx, path)
	if err == nil {
		d.files[path] = string(content)
	}
	return stat, err
}

func (d *diskStub) Create(ctx context.Context, path string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.targets = append(d.targets, path)
	if d.createErr != nil {
		return d.createErr
	}
	d.files[path] = string(content)
	return nil
}

func (d *diskStub) ListFileChanges(context.Context, host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, errors.New("the test gives no feed")
}

func (d *diskStub) ReadBytes(ctx context.Context, path string, _, _ int64) (host.ByteRange, error) {
	content, stat, err := d.Read(ctx, path)
	return host.ByteRange{Content: content, Stat: stat}, err
}

func (d *diskStub) MoveFile(ctx context.Context, from, to string, _ *domain.FileStat) (host.MoveFileResult, error) {
	content, _, err := d.Read(ctx, from)
	if err != nil {
		return host.MoveFileResult{}, err
	}
	delete(d.files, from)
	d.files[to] = string(content)
	return host.MoveFileResult{Count: 1}, nil
}

func (d *diskStub) RemoveFile(ctx context.Context, path string, _ *domain.FileStat) (host.RemoveFileResult, error) {
	if _, err := d.StatFile(ctx, path); err != nil {
		return host.RemoveFileResult{}, err
	}
	delete(d.files, path)
	return host.RemoveFileResult{Count: 1}, nil
}

func (d *diskStub) PlaceFile(ctx context.Context, _, path, _ string, _ *domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{Path: path}, d.Create(ctx, path, nil)
}

type scriptedFeed struct {
	ports.Files
	handler func(q host.FileChangeQuery) (host.FileChangePage, error)
}

func (f *scriptedFeed) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	return f.handler(q)
}

func createPagedFeed(t *testing.T, disk ports.Files, pages ...host.FileChangePage) ports.Files {
	t.Helper()
	count := 0
	// A test names every read of the feed: a read more or less than its pages is a failure.
	t.Cleanup(func() {
		if count != len(pages) {
			t.Errorf("the feed was read %d times, want %d", count, len(pages))
		}
	})
	return &scriptedFeed{Files: disk, handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
		count++
		if count > len(pages) {
			return host.FileChangePage{}, errors.New("the test gives no more pages")
		}
		return pages[count-1], nil
	}}
}

func createPage(changes ...host.FileChange) host.FileChangePage {
	return host.FileChangePage{Changes: changes, Next: host.FileChangeCursor{FeedID: "feed", Seq: int64(len(changes))}}
}

func createLoad(files ...host.FileChange) []host.FileChangePage {
	// The end of the feed, the files of the vault, and the changes since that end.
	return []host.FileChangePage{createPage(), createPage(files...), createPage()}
}

func createChange(event string, source, seq int64, path string) host.FileChange {
	return host.FileChange{SourceID: source, Path: path, Event: event, Seq: seq}
}
