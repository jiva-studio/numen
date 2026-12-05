package receive

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
)

func TestGetStatus_CopiesTimeAndConflictCount(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 23, 14, 30, 0, 0, time.UTC)

	empty := getStatus(restore.PullResult{}, now)
	if !empty.LastSyncedAt.Equal(now) || empty.ConflictCount != 0 {
		t.Fatalf("empty status = %+v, want time %v and 0 conflicts", empty, now)
	}

	withConflicts := getStatus(restore.PullResult{Conflicts: []string{"a.md", "b.md"}}, now)
	if !withConflicts.LastSyncedAt.Equal(now) || withConflicts.ConflictCount != 2 {
		t.Fatalf("status = %+v, want time %v and 2 conflicts", withConflicts, now)
	}
}
