package datafiles_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// heldStore is a store in memory whose Stat answers when released is closed, so two checks can be held at once.
type heldStore struct {
	mu       sync.Mutex
	files    map[string][]byte
	checks   int
	released chan struct{}
}

func (s *heldStore) Stat(_ context.Context, _ domain.Vault, name string) (domain.FileStat, error) {
	s.mu.Lock()
	content, isThere := s.files[name]
	s.checks++
	s.mu.Unlock()
	<-s.released
	if !isThere {
		return domain.FileStat{}, fs.ErrNotExist
	}
	return domain.FileStat{Path: name, Size: int64(len(content))}, nil
}

type openFile struct{ *bytes.Reader }

func (openFile) Close() error { return nil }

func (s *heldStore) Open(_ context.Context, _ domain.Vault, name string) (io.ReadSeekCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return openFile{bytes.NewReader(s.files[name])}, nil
}

func (s *heldStore) List(context.Context, domain.Vault, string) ([]domain.FileStat, error) {
	return nil, nil
}

func (s *heldStore) Write(_ context.Context, _ domain.Vault, name string, from io.Reader) error {
	content, err := io.ReadAll(from)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[name] = content
	return err
}

func (s *heldStore) Remove(_ context.Context, _ domain.Vault, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, name)
	return nil
}

func TestWrite_WithTwoCreatesOfOneFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &heldStore{files: map[string][]byte{}, released: make(chan struct{})}
		paths := datafiles.Paths{Folder: ".numen", ListEntries: func() []vaultdata.Entry {
			return []vaultdata.Entry{{Mask: "demo/*.db"}}
		}}
		write := datafiles.NewWrite(paths, store, store, nil)
		created := make(chan error, 2)
		for range 2 {
			go func() {
				created <- write.ExecuteCreate(t.Context(), domain.Vault{ID: "v1"}, ".numen/demo/atlas.db", []byte("atlas"))
			}()
		}

		synctest.Wait()
		store.mu.Lock()
		checks := store.checks
		store.mu.Unlock()
		close(store.released)
		first, second := <-created, <-created

		if checks != 1 {
			t.Errorf("%d calls checked the path at once, want 1", checks)
		}
		if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), vault.ErrAlreadyExists) {
			t.Errorf("ExecuteCreate() = %v and %v, want one file created and one refusal", first, second)
		}
	})
}

func TestWrite_RecordsAFileOfTheApplicationBeforeThePluginsAreTold(t *testing.T) {
	store := &heldStore{files: map[string][]byte{}, released: make(chan struct{})}
	close(store.released)
	paths := datafiles.Paths{Folder: ".numen", ListEntries: func() []vaultdata.Entry {
		return []vaultdata.Entry{{ID: "texts", Mask: "texts/*.gz"}, {Owner: "demo", ID: "atlas", Mask: "demo/*.db"}}
	}}
	var calls []string
	write := datafiles.NewWrite(paths, store, store, func(_ domain.VaultID, _ vaultdata.Entry, name string) { calls = append(calls, "report "+name) }).
		WithArrival(func(_ context.Context, _ domain.Vault, entryID, name string) {
			calls = append(calls, "arrive "+entryID+" "+name)
		})

	for _, path := range []string{".numen/texts/page.gz", ".numen/demo/atlas.db"} {
		if err := write.ExecuteCreate(t.Context(), domain.Vault{ID: "v1"}, path, []byte("words")); err != nil {
			t.Fatal(err)
		}
	}

	if want := []string{"arrive texts texts/page.gz", "report texts/page.gz", "report demo/atlas.db"}; !slices.Equal(calls, want) {
		t.Errorf("the calls are %q, want %q", calls, want)
	}
}
