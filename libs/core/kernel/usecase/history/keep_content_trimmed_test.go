package history_test

import (
	"context"
	"io/fs"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// isHistoryEmpty reports whether no content file is left. A trim may remove files while it walks them, so a walk
// that fails counts as not empty yet.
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
		if err := keep.Execute(ctx); err != nil {
			t.Errorf("trim: %v", err)
		}
	})

	testsupport.WaitFor(t, f.isHistoryEmpty)
	f.write(t.Context(), t, "Beta.md", getProse(12))
	testsupport.WaitFor(t, func() bool {
		f.clock.Advance(time.Hour)
		return f.isHistoryEmpty()
	})
}
