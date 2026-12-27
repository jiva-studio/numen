package vaulttest

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Store is the folder and the cache of the plugin in the store of one vault.
type Store struct {
	calls    *calls
	mu       sync.Mutex
	files    map[string][]byte
	cache    map[string][]byte
	fileErrs map[string]error
}

func newStore(on *calls) *Store {
	return &Store{
		calls: on, mu: sync.Mutex{}, files: map[string][]byte{}, cache: map[string][]byte{}, fileErrs: map[string]error{},
	}
}

// FailFile makes the calls on the file return the error.
func (s *Store) FailFile(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileErrs[name] = err
}

// WriteFile replaces the file, as another program does.
func (s *Store) WriteFile(name string, content []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[name] = bytes.Clone(content)
}

func (s *Store) Read(ctx context.Context, name string) ([]byte, error) {
	if err := s.calls.check(ctx, "Store.Read"); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fileErrs[name]; err != nil {
		return nil, err
	}
	content, isFound := s.files[name]
	if !isFound {
		return nil, host.ErrNotExist
	}
	return bytes.Clone(content), nil
}

func (s *Store) Append(ctx context.Context, name string, content []byte) error {
	if err := s.calls.check(ctx, "Store.Append"); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.fileErrs[name]; err != nil {
		return err
	}
	s.files[name] = append(s.files[name], content...)
	return nil
}

func (s *Store) List(ctx context.Context) ([]host.StoreFile, error) {
	if err := s.calls.check(ctx, "Store.List"); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]host.StoreFile, 0, len(s.files))
	for _, name := range slices.Sorted(maps.Keys(s.files)) {
		out = append(out, host.StoreFile{Name: name, Size: int64(len(s.files[name]))})
	}
	return out, nil
}

func (s *Store) ReadCache(ctx context.Context, name string) (content []byte, isFound bool, err error) {
	if err := s.calls.check(ctx, "ReadCache"); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	content, isFound = s.cache[name]
	return bytes.Clone(content), isFound, nil
}

func (s *Store) WriteCache(ctx context.Context, name string, content []byte) error {
	if err := s.calls.check(ctx, "WriteCache"); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[name] = bytes.Clone(content)
	return nil
}
