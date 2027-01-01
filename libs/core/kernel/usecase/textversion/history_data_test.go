package textversion_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
)

type historyStore struct {
	machineport.Timer
	failures map[string]error
	steps    []string
	claims   int
	busy     int
	waits    []time.Duration
}

func (s *historyStore) record(step string) error {
	s.steps = append(s.steps, step)
	return s.failures[step]
}

func (s *historyStore) Claim(_ context.Context, _ domain.Vault, folder string) (func() error, error) {
	s.claims++
	if s.claims <= s.busy {
		return nil, vault.ErrClaimed
	}
	if err := s.record("claim " + folder); err != nil {
		return nil, err
	}
	return func() error { return s.record("release") }, nil
}

func (s *historyStore) Wait(_ context.Context, delay time.Duration) error {
	s.waits = append(s.waits, delay)
	return s.failures["wait"]
}

func (s *historyStore) List(_ context.Context, _ domain.Vault, folder string) ([]domain.FileStat, error) {
	return []domain.FileStat{{Path: "history/one.db"}, {Path: "history/notes.md"}, {Path: "history/two.db"}}, s.record("list " + folder)
}

func (s *historyStore) Remove(_ context.Context, _ domain.Vault, path string) error {
	return s.record("remove " + path)
}

func (s *historyStore) ListVaultHashes(_ context.Context, id domain.VaultID) ([]string, error) {
	return []string{"shared", "private"}, s.record("hashes " + string(id))
}

func (s *historyStore) RemoveVaultEntries(_ context.Context, id domain.VaultID) error {
	return s.record("entries " + string(id))
}

func (s *historyStore) ListReferencedHashes(context.Context) ([]string, error) {
	return []string{"shared"}, s.record("references")
}

func (s *historyStore) RemoveContent(_ context.Context, hash string) error {
	return s.record("remove " + hash)
}

func (s *historyStore) RunLocked(_ context.Context, run func() error) error {
	if err := s.record("lock"); err != nil {
		return err
	}
	defer func() { s.steps = append(s.steps, "unlock") }()
	return run()
}

func (s *historyStore) removeHistory(t *testing.T) error {
	t.Helper()
	data := textversion.NewHistoryData(textversion.HistoryDataDeps{
		Files: s, Entries: s, References: s, Contents: s, Timer: s,
		Report: func(id domain.VaultID) { s.steps = append(s.steps, "report "+string(id)) },
	})
	return data.RemoveData(t.Context(), domain.Vault{ID: "v1"})
}

func TestDeletingCoreHistoryUsesItsRegisteredRemoval(t *testing.T) {
	s := newScene(t)
	store := &historyStore{}
	history := textversion.NewHistoryData(textversion.HistoryDataDeps{
		Files: store, Entries: store, References: store, Contents: store, Timer: store,
		Report: func(id domain.VaultID) { store.steps = append(store.steps, "report "+string(id)) },
	})
	data := textversion.NewPluginData(s.versions.Versions, s.stores.Folders).
		WithCoreData(map[string]textversion.DataRemoval{"history": history})
	if err := data.DeletePluginData(t.Context(), s.vault, "history"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(store.steps, "entries "+string(s.vault.ID)) || !slices.Contains(store.steps, "report "+string(s.vault.ID)) {
		t.Errorf("steps = %v", store.steps)
	}
}

func TestRemovingHistoryKeepsSharedContentAndUnrelatedFiles(t *testing.T) {
	t.Parallel()
	s := &historyStore{busy: 1, failures: map[string]error{"remove history/one.db": edit.ErrNotExist}}
	if err := s.removeHistory(t); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"claim history", "lock", "hashes v1", "entries v1", "unlock",
		"list history", "remove history/one.db", "remove history/two.db",
		"lock", "references", "remove private", "unlock", "release", "report v1",
	}
	if !slices.Equal(s.steps, want) || !slices.Equal(s.waits, []time.Duration{100 * time.Millisecond}) {
		t.Errorf("steps = %v, waits = %v, want %v and one 100 ms wait", s.steps, s.waits, want)
	}
}

func TestRemovingHistoryWithoutAFolderStillDropsEntriesAndPrivateContent(t *testing.T) {
	t.Parallel()
	s := &historyStore{failures: map[string]error{"list history": edit.ErrNotExist}}
	if err := s.removeHistory(t); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.steps, "entries v1") || !slices.Contains(s.steps, "remove private") || slices.Contains(s.steps, "remove history/one.db") {
		t.Errorf("steps = %v", s.steps)
	}
}

func TestRemovingHistoryReleasesTheFolderAndReportsFailures(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"lock", "hashes v1", "entries v1", "list history", "remove history/one.db", "references", "remove private", "release"} {
		s := &historyStore{failures: map[string]error{step: errBroken}}
		err := s.removeHistory(t)
		if !errors.Is(err, errBroken) || s.steps[len(s.steps)-1] != "release" || slices.Contains(s.steps, "report v1") {
			t.Errorf("%s: error = %v, steps = %v", step, err, s.steps)
		}
	}
}

func TestRemovingHistoryStopsWaitingForTheFolder(t *testing.T) {
	t.Parallel()
	for _, step := range []struct {
		name     string
		busy     int
		failures map[string]error
		claims   int
		want     error
	}{
		{"another writer holds the folder", 50, nil, 50, vault.ErrClaimed},
		{"the wait is canceled", 1, map[string]error{"wait": context.Canceled}, 1, context.Canceled},
		{"the claim fails", 0, map[string]error{"claim history": errBroken}, 1, errBroken},
	} {
		s := &historyStore{busy: step.busy, failures: step.failures}
		if err := s.removeHistory(t); !errors.Is(err, step.want) || s.claims != step.claims || len(s.steps) > 1 {
			t.Errorf("%s: error = %v, claims = %d, steps = %v", step.name, err, s.claims, s.steps)
		}
	}
}
