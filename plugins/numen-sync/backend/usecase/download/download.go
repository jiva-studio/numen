// Package download brings the body of one file of any size down from the sync server into the store folder of the
// plugin as a staged file, opening it chunk by chunk, and goes on from the chunk it reached after a break.
package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

var (
	// ErrIntegrity means the bytes the server sent are not the blob its revision names.
	ErrIntegrity = transfer.ErrIntegrity
	// ErrBlobMissing means the server has no blob for a revision.
	ErrBlobMissing = transfer.ErrBlobMissing
)

const (
	stageSize = 1 << 20
)

// Deps are what the use case needs. Parts, which reads a big blob several parts at once, Clock, which times how often a
// download keeps its position, and Progress, which counts the bytes a pass brings down, may be nil: then a big blob comes
// as one stream, a download keeps its position by its bytes alone, and nothing is counted.
type Deps struct {
	Blobs    ports.BlobReader
	Parts    ports.BlobParts
	Cipher   ports.BlobDecoder
	Entries  ports.DownloadEntries
	Records  ports.Records
	Host     ports.Host
	Digests  ports.Digests
	Clock    ports.Clock
	Progress ports.TransferProgress
}

// DownloadFile stages the body of a file.
type DownloadFile struct {
	deps Deps

	mu     sync.Mutex
	vaults map[domain.VaultID]*vaultState
	files  map[string]*fileTurn
}

// vaultState is the lock of the download entries of a vault and the count of the holds of each staged name in it.
type vaultState struct {
	entries sync.Mutex
	held    map[string]int
}

func getVaultState(vaults map[domain.VaultID]*vaultState, vault domain.VaultID) *vaultState {
	state, isKnown := vaults[vault]
	if !isKnown {
		state = &vaultState{entries: sync.Mutex{}, held: map[string]int{}}
		vaults[vault] = state
	}
	return state
}

type fileTurn struct {
	slot  chan struct{}
	users int
}

// NewDownloadFile returns the use case over the dependencies.
func NewDownloadFile(deps Deps) *DownloadFile {
	return &DownloadFile{deps: deps, mu: sync.Mutex{}, vaults: map[domain.VaultID]*vaultState{}, files: map[string]*fileTurn{}}
}

// Hold keeps Sweep from deleting the staged file of the name in the vault until the returned function is called.
func (u *DownloadFile) Hold(vault domain.VaultID, name string) func() {
	u.mu.Lock()
	defer u.mu.Unlock()
	state := getVaultState(u.vaults, vault)
	state.held[name]++
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if state.held[name]--; state.held[name] <= 0 {
			delete(state.held, name)
		}
	}
}

func (u *DownloadFile) isHeld(vault domain.VaultID, name string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	state, isKnown := u.vaults[vault]
	return isKnown && state.held[name] > 0
}

func (u *DownloadFile) takeTurn(ctx context.Context, vault domain.VaultID, fileID []byte) (func(), error) {
	key := string(vault) + "\x00" + string(fileID)
	u.mu.Lock()
	turn, isKnown := u.files[key]
	if !isKnown {
		turn = &fileTurn{slot: make(chan struct{}, 1), users: 0}
		u.files[key] = turn
	}
	turn.users++
	u.mu.Unlock()
	leave := func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if turn.users--; turn.users == 0 {
			delete(u.files, key)
		}
	}
	select {
	case turn.slot <- struct{}{}:
		return func() {
			<-turn.slot
			leave()
		}, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}

func (u *DownloadFile) lockEntries(vault domain.VaultID) func() {
	u.mu.Lock()
	state := getVaultState(u.vaults, vault)
	u.mu.Unlock()
	state.entries.Lock()
	return state.entries.Unlock
}

// Execute brings the file down into a staged file of the store folder, checks it against the hash of its blob and
// its plain hash, and returns the name of the staged file. Two downloads of one file, by a pass and by a fetch on
// demand, take turns, since both write the one staged file of it.
func (u *DownloadFile) Execute(ctx context.Context, in transfer.DownloadInput) (string, error) {
	leave, err := u.takeTurn(ctx, in.Vault, in.FileID)
	if err != nil {
		return "", err
	}
	defer leave()
	r := &run{lockEntries: u.lockEntries, deps: u.deps, in: in, store: u.deps.Host.Store(in.Vault)}
	defer u.Hold(in.Vault, note.GetStoredName(r.in.FileID))()
	if in.BlobSize <= note.BigFileLimit {
		err = r.stageWhole(ctx)
	} else {
		err = r.stageStream(ctx)
	}
	if errors.Is(err, ErrIntegrity) || errors.Is(err, ErrBlobMissing) {
		return "", errors.Join(err, r.discard(ctx))
	}
	return note.GetStoredName(r.in.FileID), err
}

// Forget drops the kept state of the download of a file once it is placed.
func (u *DownloadFile) Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error {
	defer u.lockEntries(vault)()
	entries, err := u.deps.Entries.ReadDownloads(ctx, vault)
	if err != nil {
		return err
	}
	kept := withoutFile(entries, fileID)
	if len(kept) == len(entries) {
		return nil
	}
	return u.deps.Entries.WriteDownloads(ctx, vault, kept)
}

// Discard deletes the staged file of a download and its state, after a download of the file that runs.
func (u *DownloadFile) Discard(ctx context.Context, vault domain.VaultID, fileID []byte) error {
	leave, err := u.takeTurn(ctx, vault, fileID)
	if err != nil {
		return err
	}
	defer leave()
	r := &run{lockEntries: u.lockEntries, deps: u.deps, in: transfer.DownloadInput{
		Vault: vault, RemoteID: nil, FileID: fileID, Path: "", BlobID: nil, BlobHash: nil, BlobSize: 0, Key: [32]byte{}, Hash: "", Size: 0, HeadRev: nil, Baseline: nil,
		IsCounted: false,
	}, store: u.deps.Host.Store(vault)}
	return r.discard(ctx)
}

// Sweep deletes the staged files of the vault that no kept download names. A file a fetch left is kept while a record
// of a file the vault still lists as absent names its blob, so that the next fetch goes on from it; every other file
// of a fetch is left over from a crash or from a file that is gone, unless a running fetch holds it.
func (u *DownloadFile) Sweep(ctx context.Context, vault domain.VaultID) error {
	store := u.deps.Host.Store(vault)
	files, err := store.List(ctx)
	if err != nil {
		return err
	}
	keptFetches, failure := u.getKeptFetches(ctx, vault, files)
	defer u.lockEntries(vault)()
	entries, err := u.deps.Entries.ReadDownloads(ctx, vault)
	if err != nil {
		return err
	}
	isFetchKnown := failure == nil
	for _, file := range files {
		isStaged := strings.HasSuffix(file.Name, ".part") && !note.IsFetchName(file.Name)
		isNamed := slices.ContainsFunc(entries, func(e transfer.DownloadEntry) bool { return e.StagedName == file.Name })
		isFetch := isFetchKnown && note.IsFetchName(file.Name) && !keptFetches[file.Name]
		if (isStaged && !isNamed || isFetch) && !u.isHeld(vault, file.Name) {
			failure = errors.Join(failure, store.Delete(ctx, file.Name))
		}
	}
	return failure
}

func (u *DownloadFile) getKeptFetches(ctx context.Context, vault domain.VaultID, files []host.StoreFile) (map[string]bool, error) {
	kept := map[string]bool{}
	if !slices.ContainsFunc(files, func(file host.StoreFile) bool { return note.IsFetchName(file.Name) }) {
		return kept, nil
	}
	listed, err := u.deps.Host.GetAbsent(vault).ListAbsentFiles(ctx)
	if err != nil {
		return nil, err
	}
	records, err := u.deps.Records.ReadRecords(ctx, vault)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if slices.ContainsFunc(listed, func(one host.AbsentFile) bool { return one.Path == record.Path }) {
			kept[note.GetFetchPartName(record.BlobID)] = true
		}
	}
	return kept, nil
}

func withoutFile(entries []transfer.DownloadEntry, fileID []byte) []transfer.DownloadEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e transfer.DownloadEntry) bool { return bytes.Equal(e.FileID, fileID) })
}

type run struct {
	lockEntries func(domain.VaultID) func()
	deps        Deps
	in          transfer.DownloadInput
	store       ports.Store
}

func (r *run) discard(ctx context.Context) error {
	defer r.lockEntries(r.in.Vault)()
	entries, err := r.deps.Entries.ReadDownloads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return errors.Join(r.store.Delete(ctx, note.GetStoredName(r.in.FileID)), r.deps.Entries.WriteDownloads(ctx, r.in.Vault, withoutFile(entries, r.in.FileID)))
}

func (r *run) stageWhole(ctx context.Context) error {
	blob, err := r.deps.Blobs.GetBlobPart(ctx, r.in.RemoteID, r.in.BlobID, 0, checkedint.ClampUint64ToInt64(r.in.BlobSize))
	if err != nil {
		return err
	}
	r.deps.addMovedBytes(r.in, int64(len(blob)))
	if sum := sha256.Sum256(blob); !bytes.Equal(sum[:], r.in.BlobHash) {
		return ErrIntegrity
	}
	plain, err := r.deps.Cipher.Open(r.in.Key, [16]byte(r.in.FileID), blob)
	if err != nil || note.Hash(plain) != r.in.Hash {
		return ErrIntegrity
	}
	return writeStageFile(ctx, r.store, note.GetStoredName(r.in.FileID), plain)
}

// StagePlain stages the plain bytes of a file read whole and returns the name of the staged file.
func (u *DownloadFile) StagePlain(ctx context.Context, vault domain.VaultID, fileID, plain []byte) (string, error) {
	name := note.GetStoredName(fileID)
	return name, writeStageFile(ctx, u.deps.Host.Store(vault), name, plain)
}

func writeStageFile(ctx context.Context, store ports.Store, name string, plain []byte) error {
	if err := store.Delete(ctx, name); err != nil {
		return err
	}
	for start := 0; start == 0 || start < len(plain); start += stageSize {
		if err := store.Append(ctx, name, plain[start:min(start+stageSize, len(plain))]); err != nil {
			return err
		}
	}
	return nil
}

func (d Deps) addMovedBytes(in transfer.DownloadInput, n int64) {
	if in.IsCounted && d.Progress != nil && n > 0 {
		d.Progress.AddMovedBytes(in.Vault, n)
	}
}

func (d Deps) getNow() time.Time {
	if d.Clock == nil {
		return time.Time{}
	}
	return d.Clock.Now()
}

// AddPendingBytes counts bytes the pass over the vault must bring down.
func (u *DownloadFile) AddPendingBytes(vault domain.VaultID, n int64) {
	if u.deps.Progress != nil {
		u.deps.Progress.AddPendingBytes(vault, n)
	}
}

// AddMovedBytes counts bytes the pass over the vault brought down.
func (u *DownloadFile) AddMovedBytes(vault domain.VaultID, n int64) {
	if u.deps.Progress != nil {
		u.deps.Progress.AddMovedBytes(vault, n)
	}
}
