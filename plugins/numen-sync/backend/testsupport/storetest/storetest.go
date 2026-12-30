// Package storetest is a stub of the host for the tests that reach only the list of the vaults and their store folders.
// It returns what a test gives it.
package storetest

import (
	"bytes"
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Host is a list of vaults that list no absent file, with a store folder each. PutLists are the vaults an empty list of
// absent files was put for. The calls of
// ports.Host for the files and the transfers of a vault are not set, and a test that makes one panics.
type Host struct {
	ports.Host
	Vaults    []domain.Vault
	VaultsErr error
	Stores    map[domain.VaultID]*Store
	PutLists  []domain.VaultID
}

// NewHost returns the host of the vaults with these identities, each with an empty store folder.
func NewHost(ids ...domain.VaultID) *Host {
	h := &Host{Host: nil, Vaults: nil, VaultsErr: nil, Stores: map[domain.VaultID]*Store{}, PutLists: nil}
	for _, id := range ids {
		h.Vaults = append(h.Vaults, domain.Vault{ID: id, Name: string(id), Path: "/vaults/" + string(id), ManagedBy: ""})
		h.Stores[id] = NewStore()
	}
	return h
}

func (h *Host) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return h.Vaults, h.VaultsErr
}

func (h *Host) GetAbsent(id domain.VaultID) ports.Absent {
	return noAbsentFiles{Absent: nil, host: h, id: id}
}

func (h *Host) Store(id domain.VaultID) ports.Store { return h.Stores[id] }

type noAbsentFiles struct {
	ports.Absent
	host *Host
	id   domain.VaultID
}

func (a noAbsentFiles) PutAbsentFiles(_ context.Context, files []host.AbsentFile) error {
	if len(files) > 0 {
		return errors.New("the vaults of this host list no absent file")
	}
	a.host.PutLists = append(a.host.PutLists, a.id)
	return nil
}

func (noAbsentFiles) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) { return nil, nil }

// Store is the files of one store folder by name. A call returns the error set for it, and WriteCount counts the calls
// of Write. It has no lock: the state of the plugin makes the calls of one vault one after another.
type Store struct {
	ports.Store
	Files      map[string][]byte
	WriteCount int
	ReadErr    error
	WriteErr   error
	DeleteErr  error
}

// NewStore returns a store folder with no files.
func NewStore() *Store {
	return &Store{Store: nil, Files: map[string][]byte{}, WriteCount: 0, ReadErr: nil, WriteErr: nil, DeleteErr: nil}
}

// Fail makes every call on the folder return the error.
func (s *Store) Fail(err error) { s.ReadErr, s.WriteErr, s.DeleteErr = err, err, err }

func (s *Store) Read(ctx context.Context, name string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.ReadErr != nil {
		return nil, s.ReadErr
	}
	content, isFound := s.Files[name]
	if !isFound {
		return nil, host.ErrNotExist
	}
	return bytes.Clone(content), nil
}

func (s *Store) Write(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.WriteCount++
	if s.WriteErr != nil {
		return s.WriteErr
	}
	s.Files[name] = bytes.Clone(content)
	return nil
}

func (s *Store) Append(ctx context.Context, name string, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.WriteErr != nil {
		return s.WriteErr
	}
	s.Files[name] = append(s.Files[name], content...)
	return nil
}

func (s *Store) List(ctx context.Context) ([]host.StoreFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	files := make([]host.StoreFile, 0, len(s.Files))
	for name, content := range s.Files {
		files = append(files, host.StoreFile{Name: name, Size: int64(len(content))})
	}
	return files, s.ReadErr
}

func (s *Store) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.DeleteErr != nil {
		return s.DeleteErr
	}
	delete(s.Files, name)
	return nil
}
