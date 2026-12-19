package history_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const unlimited = int64(1) << 40

func (f historyFixture) trim(t *testing.T, limit int64) {
	t.Helper()
	if err := history.NewTrimContent(f.db.Vaults().History(), f.objects, f.clock, limit).Execute(t.Context()); err != nil {
		t.Fatalf("trim: %v", err)
	}
}

func TestContentPastTheLimitIsDroppedOldestFirst(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1), "Beta.md": getProse(2), "Gamma.md": getProse(3)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Beta.md", getProse(12))
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Gamma.md", getProse(13))
	limit := f.getHistorySize(t) - 1

	f.trim(t, limit)

	if size := f.getHistorySize(t); size > limit {
		t.Errorf("the content takes %d bytes, past the limit of %d", size, limit)
	}
	oldest := []string{domain.HashContent([]byte(getProse(1))), domain.HashContent([]byte(getProse(11)))}
	if f.isContentKept(t, oldest[0]) && f.isContentKept(t, oldest[1]) {
		t.Error("the content of the oldest version is still kept")
	}
	for _, seed := range []uint64{2, 12, 3, 13} {
		if !f.isContentKept(t, domain.HashContent([]byte(getProse(seed)))) {
			t.Errorf("the content of a newer version (prose %d) was dropped before the oldest", seed)
		}
	}
}

func TestRowsStayWhenTheirContentIsDropped(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))

	f.trim(t, 0)

	entries := f.fileEntries(t, "Alpha.md")
	if len(entries) != 1 {
		t.Fatalf("%d entries after the content was dropped, want the row kept", len(entries))
	}
	if f.isContentKept(t, entries[0].HashBefore) || f.isContentKept(t, entries[0].HashAfter) {
		t.Error("content is kept past a limit of zero")
	}
}

func TestContentInsideTheLimitIsStored(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))

	f.trim(t, f.getHistorySize(t))

	for _, seed := range []uint64{1, 11} {
		if !f.isContentKept(t, domain.HashContent([]byte(getProse(seed)))) {
			t.Errorf("the content of prose %d was dropped under the limit", seed)
		}
	}
}

func TestUnreferencedContentYoungerThanAnHourIsStored(t *testing.T) {
	f := openHistoryFixture(t, nil)
	hash, err := f.objects.PutContent(t.Context(), []byte(getProse(5)))
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Set(testsupport.GetMachine().Now().Add(30 * time.Minute))

	f.trim(t, unlimited)

	if !f.isContentKept(t, hash) {
		t.Error("content no row references yet was removed within the hour another process may need to reference it")
	}
}

func TestUnreferencedContentOlderThanAnHourIsRemoved(t *testing.T) {
	f := openHistoryFixture(t, nil)
	hash, err := f.objects.PutContent(t.Context(), []byte(getProse(5)))
	if err != nil {
		t.Fatal(err)
	}
	f.clock.Set(testsupport.GetMachine().Now().Add(2 * time.Hour))

	f.trim(t, unlimited)

	if f.isContentKept(t, hash) {
		t.Error("content no row references is kept after an hour")
	}
}

func TestReferencedContentOlderThanAnHourIsStored(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Alpha.md": getProse(1)})
	f.write(t.Context(), t, "Alpha.md", getProse(11))
	f.clock.Set(testsupport.GetMachine().Now().Add(2 * time.Hour))

	f.trim(t, unlimited)

	for _, seed := range []uint64{1, 11} {
		if !f.isContentKept(t, domain.HashContent([]byte(getProse(seed)))) {
			t.Errorf("the content of prose %d, which a row references, was removed", seed)
		}
	}
}
