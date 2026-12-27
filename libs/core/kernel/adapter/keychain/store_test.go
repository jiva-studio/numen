package keychain

import (
	"context"
	"time"

	"github.com/zalando/go-keyring"
)

func newTestStore(dir string) *Store {
	store := NewStore(dir, func(ctx context.Context, d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	})
	store.UsePlaintextFile()
	return store
}

type unavailableKeychain struct{}

func (unavailableKeychain) Get(string) (string, error) { return "", keyring.ErrUnsupportedPlatform }

func (unavailableKeychain) Set(string, string) error { return keyring.ErrUnsupportedPlatform }

func (unavailableKeychain) Delete(string) error { return keyring.ErrUnsupportedPlatform }

type stubBackend struct {
	getFn    func(name string) (string, error)
	setFn    func(name, key string) error
	deleteFn func(name string) error
}

func (b *stubBackend) Get(name string) (string, error) {
	if b.getFn != nil {
		return b.getFn(name)
	}
	return "", keyring.ErrNotFound
}

func (b *stubBackend) Set(name, key string) error {
	if b.setFn != nil {
		return b.setFn(name, key)
	}
	return nil
}

func (b *stubBackend) Delete(name string) error {
	if b.deleteFn != nil {
		return b.deleteFn(name)
	}
	return keyring.ErrNotFound
}

func newStubStore(dir string, backend keychainBackend) *Store {
	store := NewStore(dir, waitOnTimer)
	store.backend = backend
	return store
}
