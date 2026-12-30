package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// StoreFiles opens a file outside the vault by its name.
type StoreFiles interface {
	Open(ctx context.Context, name string) (io.ReadCloser, error)
}

// StoreOpener opens a file outside the vault by its name, with its size.
type StoreOpener interface {
	Open(ctx context.Context, name string) (io.ReadSeekCloser, int64, error)
}

type openedStoreFiles struct{ opener StoreOpener }

func NewStoreFiles(opener StoreOpener) StoreFiles { return openedStoreFiles{opener: opener} }

func (s openedStoreFiles) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	opened, _, err := s.opener.Open(ctx, name)
	return opened, err
}

// EvictWriters opens a vault for deleting the bytes of its files.
type EvictWriters interface {
	OpenFileMover(v domain.Vault) (vaultport.FileMover, error)
}

// PutAbsentFiles lists files whose bytes are not on this device. It refuses a path that holds a file
// of another hash. From the first call on, also one with no file, the provider lists files of the vault.
type PutAbsentFiles struct {
	readers      vaultport.VaultReaders
	absent       vaultport.AbsentFiles
	lists        FileLists
	reportListed func(ctx context.Context, v domain.Vault, paths []string)
}

func NewPutAbsentFiles(
	readers vaultport.VaultReaders, absent vaultport.AbsentFiles, lists FileLists, reportListed func(ctx context.Context, v domain.Vault, paths []string),
) *PutAbsentFiles {
	return &PutAbsentFiles{readers: readers, absent: absent, lists: lists, reportListed: reportListed}
}

// Execute lists the files, or lists none and returns vault.ErrFilePresent when a path holds a file
// with other content. A path that holds the same content is not listed.
func (u *PutAbsentFiles) Execute(ctx context.Context, v domain.Vault, provider string, files []vault.AbsentFile) error {
	reader, err := u.readers.Open(v)
	if err != nil {
		return err
	}
	if err := u.lists.PutFileList(ctx, v, provider); err != nil {
		return err
	}
	listed := make([]vault.AbsentFile, 0, len(files))
	for _, entry := range files {
		isHeld, err := checkHeld(ctx, reader, entry)
		if err != nil {
			return err
		}
		if !isHeld {
			entry.Provider = provider
			listed = append(listed, entry)
		}
	}
	if err := u.absent.PutAbsentFiles(ctx, v, listed); err != nil {
		return err
	}
	if u.reportListed != nil && len(listed) > 0 {
		paths := make([]string, len(listed))
		for i, entry := range listed {
			paths[i] = entry.Path
		}
		u.reportListed(ctx, v, paths)
	}
	return nil
}

func checkHeld(ctx context.Context, reader vaultport.VaultReader, entry vault.AbsentFile) (bool, error) {
	stat, err := reader.StatFile(ctx, entry.Path)
	if edit.IsNoNote(err) || err == nil && stat.IsAbsent {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	hash, err := hashFile(ctx, reader, entry.Path)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(hash, entry.Hash) {
		return false, fmt.Errorf("list %s as absent: %w", entry.Path, vault.ErrFilePresent)
	}
	return true, nil
}

func hashFile(ctx context.Context, reader vaultport.VaultReader, path string) (_ string, err error) {
	file, err := reader.Open(ctx, path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return domain.HashReader(file)
}

// FillFile places the bytes of a store file at an absent path once their SHA-256 equals the hash of
// the entry.
type FillFile struct {
	readers vaultport.VaultReaders
	absent  vaultport.AbsentFiles
	writers vaultport.FolderWriters
	store   StoreFiles
	index   edit.IndexUpdater
}

func NewFillFile(
	readers vaultport.VaultReaders, absent vaultport.AbsentFiles, writers vaultport.FolderWriters, store StoreFiles, index edit.IndexUpdater,
) *FillFile {
	return &FillFile{readers: readers, absent: absent, writers: writers, store: store, index: index}
}

// Execute checks the bytes of the store file, writes them to the vault path in one atomic step, and
// removes the entry. A path that already holds the bytes of the entry is not written again and its entry is removed. A file of other bytes returns plugin.ErrHashMismatch and places nothing; a path
// that is not listed returns edit.ErrNotExist.
func (u *FillFile) Execute(ctx context.Context, v domain.Vault, path, storeName string) error {
	entry, isListed, err := u.absent.GetAbsentFile(ctx, v, path)
	if err != nil {
		return err
	}
	if !isListed {
		return fmt.Errorf("fill %s: not listed as absent: %w", path, edit.ErrNotExist)
	}
	if err := u.check(ctx, storeName, entry); err != nil {
		return err
	}
	isPlaced, err := u.hasPlaced(ctx, v, entry)
	if err != nil {
		return err
	}
	if !isPlaced {
		if err := u.place(ctx, v, path, storeName); err != nil {
			return err
		}
	}
	if err := u.absent.RemoveAbsentFiles(ctx, v, []string{path}); err != nil {
		return err
	}
	return edit.WrapIndexOutdated(u.index(ctx, v, []string{path}), path)
}

func (u *FillFile) hasPlaced(ctx context.Context, v domain.Vault, entry vault.AbsentFile) (bool, error) {
	reader, err := u.readers.Open(v)
	if err != nil {
		return false, err
	}
	isHeld, err := checkHeld(ctx, reader, entry)
	if errors.Is(err, vault.ErrFilePresent) {
		return false, nil
	}
	return isHeld, err
}

func (u *FillFile) check(ctx context.Context, storeName string, entry vault.AbsentFile) (err error) {
	source, err := u.store.Open(ctx, storeName)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	hash, err := domain.HashReader(source)
	if err != nil {
		return err
	}
	if !strings.EqualFold(hash, entry.Hash) {
		return fmt.Errorf("fill %s: %w", entry.Path, plugin.ErrHashMismatch)
	}
	return nil
}

func (u *FillFile) place(ctx context.Context, v domain.Vault, path, storeName string) (err error) {
	writer, err := u.writers.OpenFolderWriter(v)
	if err != nil {
		return err
	}
	source, err := u.store.Open(ctx, storeName)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	return writer.Import(ctx, path, source)
}

// EvictFile deletes the bytes of a file whose hash is the expected one and lists the file as absent.
type EvictFile struct {
	readers vaultport.VaultReaders
	absent  vaultport.AbsentFiles
	writers EvictWriters
}

func NewEvictFile(readers vaultport.VaultReaders, absent vaultport.AbsentFiles, writers EvictWriters) *EvictFile {
	return &EvictFile{readers: readers, absent: absent, writers: writers}
}

// Execute lists the file at path for the provider and deletes its bytes. The listing comes first, so a
// crash between the two leaves a listed file with bytes and loses nothing. A file of another hash
// returns vault.ErrChanged and is kept. So does a file saved while its hash was made: the bytes go only if
// the size and time of the file are still those the hash was made over, and the listing is taken back
// otherwise. The entry carries the size and time of the file, so the index sees no change.
func (u *EvictFile) Execute(ctx context.Context, v domain.Vault, path, expectedHash, provider string) error {
	reader, err := u.readers.Open(v)
	if err != nil {
		return err
	}
	stat, err := reader.StatFile(ctx, path)
	if err != nil {
		return err
	}
	if stat.IsAbsent {
		return nil
	}
	hash, err := hashFile(ctx, reader, path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(hash, expectedHash) {
		return fmt.Errorf("drop %s: %w", path, vault.ErrChanged)
	}
	entry := vault.AbsentFile{Path: path, Size: stat.Size, Mtime: stat.ModTime, Hash: hash, Provider: provider}
	if err := u.absent.PutAbsentFiles(ctx, v, []vault.AbsentFile{entry}); err != nil {
		return err
	}
	mover, err := u.writers.OpenFileMover(v)
	if err != nil {
		return err
	}
	if err := mover.RemoveUnchanged(ctx, path, stat); err != nil {
		if errors.Is(err, vault.ErrChanged) {
			err = errors.Join(err, u.absent.RemoveAbsentFiles(ctx, v, []string{path}))
		}
		return err
	}
	return nil
}

// ListAbsentFiles lists the files the vault shows and does not hold.
type ListAbsentFiles struct{ absent vaultport.AbsentFiles }

func NewListAbsentFiles(absent vaultport.AbsentFiles) *ListAbsentFiles {
	return &ListAbsentFiles{absent: absent}
}

func (u *ListAbsentFiles) Execute(ctx context.Context, v domain.Vault) ([]vault.AbsentFile, error) {
	return u.absent.ListAbsentFiles(ctx, v)
}

// FileLists records which providers list files of a vault.
type FileLists interface {
	PutFileList(ctx context.Context, v domain.Vault, provider string) error
}

// FileListTimes records since when the files the providers list of a vault are complete.
type FileListTimes interface {
	PutCompleteTime(ctx context.Context, v domain.Vault, provider string, at time.Time) error
}

// CompleteAbsentFiles records since when the files a provider lists of a vault are complete.
type CompleteAbsentFiles struct {
	times  FileListTimes
	report func(ctx context.Context, v domain.Vault)
}

// NewCompleteAbsentFiles returns the use case over the times. report, which may be nil, receives the vault once its time
// is recorded.
func NewCompleteAbsentFiles(times FileListTimes, report func(ctx context.Context, v domain.Vault)) *CompleteAbsentFiles {
	return &CompleteAbsentFiles{times: times, report: report}
}

// Execute records that at the time every file the vault had was on this device or listed by the provider.
func (u *CompleteAbsentFiles) Execute(ctx context.Context, v domain.Vault, provider string, at time.Time) error {
	if err := u.times.PutCompleteTime(ctx, v, provider, at); err != nil {
		return err
	}
	if u.report != nil {
		u.report(ctx, v)
	}
	return nil
}

// AbsentWriters opens a vault to place a file and to delete the bytes of one.
type AbsentWriters interface {
	vaultport.FolderWriters
	EvictWriters
}

// Absent is the use cases over the registry of the absent files of the vaults of a host.
type Absent struct {
	Put      *PutAbsentFiles
	List     *ListAbsentFiles
	Evict    *EvictFile
	Fill     *FillFromStore
	Complete *CompleteAbsentFiles
}

// AbsentDeps are what the use cases over the absent files are made over. ReportListed receives the paths that were listed
// and ReportComplete a vault whose list is complete; both may be nil.
type AbsentDeps struct {
	Readers        vaultport.VaultReaders
	Registry       vaultport.AbsentFiles
	Lists          FileLists
	Times          FileListTimes
	Writers        AbsentWriters
	Index          edit.IndexUpdater
	ReportListed   func(ctx context.Context, v domain.Vault, paths []string)
	ReportComplete func(ctx context.Context, v domain.Vault)
}

// StoreOpeners opens the store of one plugin in a vault.
type StoreOpeners func(v domain.Vault, pluginID string) (StoreOpener, error)

// FillFromStore fills an absent path from a file in the store of the calling plugin in the vault.
type FillFromStore struct {
	stores  StoreOpeners
	newFill func(store StoreFiles) *FillFile
}

// NewFillFromStore is the fill that opens the store of the calling plugin through stores and builds the fill over it for each call.
func NewFillFromStore(stores StoreOpeners, newFill func(store StoreFiles) *FillFile) *FillFromStore {
	return &FillFromStore{stores: stores, newFill: newFill}
}

// Execute fills the path from the store of the plugin in the vault: the store is opened for this call, never kept between calls.
func (u *FillFromStore) Execute(ctx context.Context, v domain.Vault, pluginID, path, storeName string) error {
	opener, err := u.stores(v, pluginID)
	if err != nil {
		return err
	}
	return u.newFill(NewStoreFiles(opener)).Execute(ctx, v, path, storeName)
}

// NewAbsent returns the use cases over the registry, or nil where there is no registry. openStore opens the store of the calling plugin in the vault of each fill.
func NewAbsent[S StoreOpener](deps AbsentDeps, openStore func(v domain.Vault, pluginID string) (S, error)) *Absent {
	if deps.Registry == nil {
		return nil
	}
	return &Absent{
		Put:   NewPutAbsentFiles(deps.Readers, deps.Registry, deps.Lists, deps.ReportListed),
		List:  NewListAbsentFiles(deps.Registry),
		Evict: NewEvictFile(deps.Readers, deps.Registry, deps.Writers),
		Fill: NewFillFromStore(openStoreOpener(openStore), func(store StoreFiles) *FillFile {
			return NewFillFile(deps.Readers, deps.Registry, deps.Writers, store, deps.Index)
		}),
		Complete: NewCompleteAbsentFiles(deps.Times, deps.ReportComplete),
	}
}

func openStoreOpener[S StoreOpener](openStore func(v domain.Vault, pluginID string) (S, error)) StoreOpeners {
	return func(v domain.Vault, pluginID string) (StoreOpener, error) {
		store, err := openStore(v, pluginID)
		if err != nil {
			return nil, err
		}
		return store, nil
	}
}
