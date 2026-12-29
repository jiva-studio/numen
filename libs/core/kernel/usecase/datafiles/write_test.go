package datafiles_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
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
