// Package hoststore keeps what Numen Sync knows of a vault in the store folder of the plugin in that vault, as
// whole JSON files.
package hoststore

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	linkFile      = "link.json"
	recordsFile   = "files.json"
	statusFile    = "status.json"
	sightingsFile = "notes.json"
	feedFile      = "feed.json"
	sharesFile    = "shares.json"
)

// State is the files of each vault in its store folder, which the adapters of this package read and write. It is the
// only writer of those files: every read and write of a vault runs under the lock of that vault, a write whose bytes
// equal the bytes last read or written is skipped, and UpdateLink reads, changes and writes the link as one step. The
// links and the journals belong to one sync server: State writes its address into them and reads those of another
// server as absent.
type State struct {
	*stores

	server string
}

type stores struct {
	host ports.Host

	pins   sync.Mutex
	owned  sync.Mutex
	mu     sync.Mutex
	vaults map[domain.VaultID]*vaultFiles

	moving sync.Mutex
	moved  map[domain.VaultID]movedBytes
}

type vaultFiles struct {
	mu         sync.Mutex
	pass       chan struct{}
	passMu     sync.Mutex
	cancelPass context.CancelCauseFunc
	preemptors int
	digests    map[string][sha256.Size]byte
}

// New returns the state kept through the host, for no sync server.
func New(vaults ports.Host) *State {
	return &State{
		stores: &stores{
			host: vaults, pins: sync.Mutex{}, owned: sync.Mutex{}, mu: sync.Mutex{}, vaults: map[domain.VaultID]*vaultFiles{},
			moving: sync.Mutex{}, moved: map[domain.VaultID]movedBytes{},
		},
		server: "",
	}
}

// WithServer returns the state for the sync server at the address. It shares the files and the locks of the vaults
// with s.
func (s *State) WithServer(address string) *State {
	normalized, err := accountprotocol.NormalizeAddress(address)
	if err != nil {
		normalized = address
	}
	return &State{stores: s.stores, server: normalized}
}

func (s *stores) getVault(id domain.VaultID) *vaultFiles {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, isKnown := s.vaults[id]
	if !isKnown {
		files = &vaultFiles{
			mu: sync.Mutex{}, pass: make(chan struct{}, 1), passMu: sync.Mutex{}, cancelPass: nil, preemptors: 0,
			digests: map[string][sha256.Size]byte{},
		}
		s.vaults[id] = files
	}
	return files
}

// Links is the link of each vault, the records of its synced files, the transfers of those files that are not finished
// and the files a recovery could not bring back, the lock of a pass over the vault and the bytes the pass moves.
type Links struct{ state *State }

// NewLinks returns the links of the vaults kept in the files of state.
func NewLinks(state *State) *Links { return &Links{state: state} }

// LockVault waits until no other holder has the vault and returns the function that releases it, or the error of ctx.
// A holder is one pass over the vault; it does not block the reads and writes of the state. The bytes a pass moves are
// counted from the lock to its release.
func (s *Links) LockVault(ctx context.Context, id domain.VaultID) (func(), error) {
	files := s.state.getVault(id)
	return s.state.acquirePass(ctx, id, files)
}

// LockPass waits until no other holder has the vault and returns a context derived from ctx that CancelAndLock cancels,
// along with the function that releases the vault. It returns ports.ErrPassCanceled if a CancelAndLock is already
// waiting for the vault.
func (s *Links) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	files := s.state.getVault(id)
	unlock, err := s.state.acquirePass(ctx, id, files)
	if err != nil {
		return nil, nil, err
	}
	passCtx, cancel := context.WithCancelCause(ctx)
	files.passMu.Lock()
	if files.preemptors > 0 {
		files.passMu.Unlock()
		cancel(ports.ErrPassCanceled)
		unlock()
		return nil, nil, ports.ErrPassCanceled
	}
	files.cancelPass = cancel
	files.passMu.Unlock()
	return passCtx, func() {
		files.passMu.Lock()
		files.cancelPass = nil
		files.passMu.Unlock()
		cancel(nil)
		unlock()
	}, nil
}

// CancelAndLock cancels any active pass holding the vault and waits until the vault is free, returning the function
// that releases it or the error of ctx.
func (s *Links) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	files := s.state.getVault(id)
	files.passMu.Lock()
	files.preemptors++
	cancel := files.cancelPass
	files.passMu.Unlock()
	if cancel != nil {
		cancel(ports.ErrPassCanceled)
	}
	defer func() {
		files.passMu.Lock()
		files.preemptors--
		files.passMu.Unlock()
	}()
	return s.state.acquirePass(ctx, id, files)
}

func (s *State) acquirePass(ctx context.Context, id domain.VaultID, files *vaultFiles) (func(), error) {
	select {
	case files.pass <- struct{}{}:
		s.clearMovedBytes(id)
		return func() {
			s.clearMovedBytes(id)
			<-files.pass
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// IsLocked reports whether a holder has the vault now.
func (s *Links) IsLocked(id domain.VaultID) bool { return len(s.state.getVault(id).pass) > 0 }

func (s *State) read(ctx context.Context, id domain.VaultID, name string, into any) (bool, error) {
	files := s.getVault(id)
	files.mu.Lock()
	defer files.mu.Unlock()
	return s.readUnderLock(ctx, id, files, name, into)
}

func (s *State) readUnderLock(ctx context.Context, id domain.VaultID, files *vaultFiles, name string, into any) (bool, error) {
	raw, err := s.host.Store(id).Read(ctx, name)
	if errors.Is(err, host.ErrNotExist) {
		delete(files.digests, name)
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}
	files.digests[name] = sha256.Sum256(raw)
	return true, nil
}

func (s *State) write(ctx context.Context, id domain.VaultID, name string, value any) error {
	files := s.getVault(id)
	files.mu.Lock()
	defer files.mu.Unlock()
	return s.writeUnderLock(ctx, id, files, name, value)
}

func (s *State) writeUnderLock(ctx context.Context, id domain.VaultID, files *vaultFiles, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	digest := sha256.Sum256(raw)
	if last, isKnown := files.digests[name]; isKnown && last == digest {
		return nil
	}
	if err := s.host.Store(id).Write(ctx, name, raw); err != nil {
		delete(files.digests, name)
		return fmt.Errorf("write %s: %w", name, err)
	}
	files.digests[name] = digest
	return nil
}

// ReadLink returns the link of the vault, vaultlink.ErrNotConnected when it has none, or vaultlink.ErrOtherServer when
// its link was made with another sync server.
func (s *Links) ReadLink(ctx context.Context, id domain.VaultID) (vaultlink.Link, error) {
	var record linkRecord
	found, err := s.state.read(ctx, id, linkFile, &record)
	if err != nil {
		return vaultlink.Link{}, err
	}
	link := fromLinkRecord(record)
	if err := s.state.checkLink(found, link); err != nil {
		return vaultlink.Link{}, err
	}
	return link, nil
}

// WriteLink replaces the link of the vault with one made with the sync server of s.
func (s *Links) WriteLink(ctx context.Context, id domain.VaultID, link vaultlink.Link) error {
	link.Server = s.state.server
	return s.state.write(ctx, id, linkFile, toLinkRecord(link))
}

// UpdateLink reads the link of the vault, runs change on it and writes the result as one step, so no other write of the
// link falls between the read and the write. It returns the error of ReadLink for a vault that has no link of the sync
// server of s.
func (s *Links) UpdateLink(ctx context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	files := s.state.getVault(id)
	files.mu.Lock()
	defer files.mu.Unlock()
	var record linkRecord
	found, err := s.state.readUnderLock(ctx, id, files, linkFile, &record)
	if err != nil {
		return err
	}
	link := fromLinkRecord(record)
	if err := s.state.checkLink(found, link); err != nil {
		return err
	}
	if err := change(&link); err != nil {
		return err
	}
	return s.state.writeUnderLock(ctx, id, files, linkFile, toLinkRecord(link))
}

func (s *State) checkLink(found bool, link vaultlink.Link) error {
	if !found {
		return vaultlink.ErrNotConnected
	}
	if !link.IsOnServer(s.server) {
		return vaultlink.ErrOtherServer
	}
	return nil
}

// ReadRecords returns what is known of the synced notes of the vault.
func (s *Links) ReadRecords(ctx context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	var document recordsDocument
	if _, err := s.state.read(ctx, id, recordsFile, &document); err != nil {
		return nil, err
	}
	return mapSlice(document.Files, fromFileRecord), nil
}

// WriteRecords replaces what is known of the synced notes of the vault.
func (s *Links) WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	return s.state.write(ctx, id, recordsFile, recordsDocument{Files: mapSlice(records, toFileRecord)})
}

// ForgetVault takes the files the vault lists and does not hold off its list, and deletes the files of the vault in
// its store folder that belong to the vault itself. The link goes last, so a failure in between leaves a vault that is
// still linked. Its position and its records go before the list: a record of a file that is neither held nor listed is
// a removal to send, and a pass without them reads the vault from the start. The pinned keys and the journals of the
// account stay.
func (s *Links) ForgetVault(ctx context.Context, id domain.VaultID) error {
	if err := s.state.resetPosition(ctx, id); err != nil {
		return err
	}
	if err := s.state.delete(ctx, id, recordsFile); err != nil {
		return err
	}
	if err := s.state.removeAbsentFiles(ctx, id); err != nil {
		return err
	}
	// Without the feed position the next scan reads every file again, so it goes before the sightings.
	for _, name := range []string{
		statusFile, feedFile, sightingsFile, uploadsFile, downloadsFile, pendingFile, absencesFile, unrestoredFile, sharesFile, linkFile,
	} {
		if err := s.state.delete(ctx, id, name); err != nil {
			return err
		}
	}
	return nil
}

func (s *State) resetPosition(ctx context.Context, id domain.VaultID) error {
	files := s.getVault(id)
	files.mu.Lock()
	defer files.mu.Unlock()
	var record linkRecord
	found, err := s.readUnderLock(ctx, id, files, linkFile, &record)
	if err != nil || !found || record.ServerSeq == 0 {
		return err
	}
	record.ServerSeq = 0
	return s.writeUnderLock(ctx, id, files, linkFile, record)
}

func (s *State) removeAbsentFiles(ctx context.Context, id domain.VaultID) error {
	listed, err := s.host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return fmt.Errorf("list the absent files: %w", err)
	}
	for _, file := range listed {
		if _, err := s.host.GetTransfers(id).RemoveFile(ctx, file.Path, nil); err != nil && !errors.Is(err, host.ErrNotExist) {
			return fmt.Errorf("remove the absent file %s: %w", file.Path, err)
		}
	}
	return nil
}
