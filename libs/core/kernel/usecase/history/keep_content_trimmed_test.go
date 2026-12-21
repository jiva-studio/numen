package history_test

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sync"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

func (f historyFixture) isHistoryEmpty() bool {
	empty := true
	err := filepath.WalkDir(f.historyDir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			empty = false
		}
		return err
	})
	return err == nil && empty
}

func TestContentIsTrimmedWhenTheWindowStartsAndEveryHourAfter(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1), "Beta.md": getProse(2)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))
	trim := history.NewTrimContent(f.db.Vaults().History(), f.objects, f.clock, 0)
	keep := history.NewKeepContentTrimmed(trim, f.clock)
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	t.Cleanup(func() {
		stop()
		running.Wait()
	})

	running.Go(func() {
		keep.Execute(ctx, func(err error) { t.Errorf("trim: %v", err) })
	})

	testsupport.WaitFor(t, f.isHistoryEmpty)
	f.write(t.Context(), t, "Beta.md", getProse(12))
	testsupport.WaitFor(t, func() bool {
		f.clock.Advance(time.Hour)
		return f.isHistoryEmpty()
	})
}

var errUnreadable = errors.New("the folder of contents is unreadable")

// unreadableOnce is the folder of contents, whose first listing fails.
type unreadableOnce struct {
	history.ContentStore
	listed sync.Once
}

func (s *unreadableOnce) ListContents(ctx context.Context) ([]historydomain.StoredContent, error) {
	isFirst := false
	s.listed.Do(func() { isFirst = true })
	if isFirst {
		return nil, errUnreadable
	}
	return s.ContentStore.ListContents(ctx)
}

func TestContentIsTrimmedAnHourAfterATrimFails(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))
	trim := history.NewTrimContent(f.db.Vaults().History(), &unreadableOnce{ContentStore: f.objects}, f.clock, 0)
	keep := history.NewKeepContentTrimmed(trim, f.clock)
	ctx, stop := context.WithCancel(t.Context())
	reported := make(chan error, 1)
	var running sync.WaitGroup
	t.Cleanup(func() {
		stop()
		running.Wait()
	})

	running.Go(func() {
		keep.Execute(ctx, func(err error) { reported <- err })
	})

	if err := <-reported; !errors.Is(err, errUnreadable) {
		t.Fatalf("reported %v, want %v", err, errUnreadable)
	}
	if f.isHistoryEmpty() {
		t.Fatal("the history was trimmed before the hour passed")
	}
	testsupport.WaitFor(t, func() bool {
		f.clock.Advance(time.Hour)
		return f.isHistoryEmpty()
	})
}
