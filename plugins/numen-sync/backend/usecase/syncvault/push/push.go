// Package push sends what changed on this device in a synced vault to the server: the moves, the removals the guard
// lets through, and the files in batches.
package push

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// State is the link and the records of a vault.
type State interface {
	ports.Links
	ports.Records
}

// ChangesReader reads what changed on this device in a vault.
type ChangesReader interface {
	Execute(ctx context.Context, id domain.VaultID, mode transfer.ScanMode) (ports.LocalChanges, error)
}

// MoveCommitter sends moves of files as new revisions and returns the answer of the server for each.
type MoveCommitter interface {
	Execute(ctx context.Context, in ports.MoveInput) ([]ports.CommitOutcome, error)
}

// RemovalCommitter sends removals of files as deleted revisions and returns the answer of the server for each.
type RemovalCommitter interface {
	Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error)
}

// Guard reports whether a pass may send removals.
type Guard interface {
	Execute(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error)
}

// Committer commits files to the server.
type Committer interface {
	Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error)
}

// Keys reads the shares of a vault again and rotates the keys that are due.
type Keys interface {
	Refresh(ctx context.Context, id domain.VaultID) ([]share.Root, error)
}

// Deps are what the pushes need. Sent, which counts the bytes of the files for the progress of the vault, may be nil.
type Deps struct {
	State   State
	Crypto  ports.Crypto
	Host    ports.Host
	Clock   ports.Clock
	Changes ChangesReader
	Guard   Guard
	Move    MoveCommitter
	Remove  RemovalCommitter
	Commit  Committer
	Keys    Keys
	Sent    ports.TransferProgress
}

// Push sends the changes of a vault to the server.
type Push struct {
	state   State
	crypto  ports.Crypto
	changes ChangesReader
	guard   Guard
	move    MoveCommitter
	remove  RemovalCommitter
	keys    Keys
	files   *files
}

// NewPush returns the use case over the dependencies.
func NewPush(deps Deps) *Push {
	return &Push{
		state: deps.State, crypto: deps.Crypto, changes: deps.Changes, guard: deps.Guard, move: deps.Move, remove: deps.Remove, keys: deps.Keys,
		files: &files{commit: deps.Commit, host: deps.Host, records: deps.State, clock: deps.Clock, sent: deps.Sent},
	}
}

// Execute sends the changes of the vault and returns what the pushes learned, also when they failed. When the server
// refused a revision sealed under an old key of a share, it reads the shares again and sends once more.
func (u *Push) Execute(ctx context.Context, in ports.PushInput) (ports.PushResult, error) {
	p := newPass(in.VaultID, in.Shares, in.Conflicts)
	p.isSettlingListed = in.IsSettlingListed
	isRetry, err := u.execute(ctx, p)
	return p.getResult(isRetry), err
}

func (u *Push) execute(ctx context.Context, p *pass) (bool, error) {
	isRetry, err := u.push(ctx, p)
	if err != nil || !p.isStaleEpoch {
		return isRetry, err
	}
	p.isStaleEpoch = false
	if p.shares, err = u.keys.Refresh(ctx, p.id); err != nil {
		return false, err
	}
	again, err := u.push(ctx, p)
	p.isSent = true
	return isRetry || again, err
}

// HasUnsent reports whether the vault has changes to send, with the files that settle listed. The result holds the
// files whose body the storage rejected and that are still unsent. With IsUnreadableRefused of the input, a file that
// cannot be read fails it with transfer.ErrUnreadable.
func (u *Push) HasUnsent(ctx context.Context, in ports.PushInput) (ports.PushResult, bool, error) {
	p := newPass(in.VaultID, in.Shares, in.Conflicts)
	found, err := u.readChanges(ctx, p, transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: in.IsUnreadableRefused})
	isUnsent := found.InternalErr != nil || len(found.Internal.Changes)+len(found.Internal.Removals) > 0 ||
		hasWork(found.Changes, found.Scan.Moves, found.Scan.Removals)
	return p.getResult(false), err == nil && isUnsent, err
}

func (u *Push) readChanges(ctx context.Context, p *pass, mode transfer.ScanMode) (ports.LocalChanges, error) {
	found, err := u.changes.Execute(ctx, p.id, mode)
	if err != nil {
		return found, err
	}
	held := p.holdBack(found.Failures, slices.Concat(found.Changes, found.Internal.Changes), u.files.clock.Now())
	found.Changes, found.Internal.Changes = splitInternal(held)
	return found, nil
}

func (u *Push) push(ctx context.Context, p *pass) (bool, error) {
	p.failed = nil
	found, err := u.readChanges(ctx, p, transfer.ScanMode{IsSettlingListed: p.isSettlingListed, IsUnreadableRefused: false})
	if err != nil {
		return false, err
	}
	records, scan := found.Records, found.Scan
	vault, err := openVault(ctx, u.state, u.crypto, p.id)
	if err != nil {
		return false, err
	}
	removals, verdict, err := u.checkRemovals(ctx, p.id, scan.Removals, len(transfer.GetNoteRecords(records)))
	if err != nil || verdict == transfer.Pause {
		return false, err
	}
	if verdict == transfer.Keep {
		return true, u.restore(ctx, p.id, records, removals)
	}
	p.isSent = hasWork(slices.Concat(found.Changes, found.Internal.Changes), scan.Moves, slices.Concat(removals, found.Internal.Removals))
	isRetry := false
	for _, step := range []func(context.Context, transfer.Vault, []transfer.FileRecord) ([]transfer.FileRecord, bool, error){
		func(ctx context.Context, v transfer.Vault, r []transfer.FileRecord) ([]transfer.FileRecord, bool, error) {
			return u.sendMoves(ctx, p, v, r, scan.Moves)
		},
		func(ctx context.Context, v transfer.Vault, r []transfer.FileRecord) ([]transfer.FileRecord, bool, error) {
			return u.sendRemovals(ctx, p, v, r, removals)
		},
		func(ctx context.Context, v transfer.Vault, r []transfer.FileRecord) ([]transfer.FileRecord, bool, error) {
			return u.files.send(ctx, p, v, r, withoutMoved(found.Changes, scan.Moves))
		},
	} {
		var retry bool
		if records, retry, err = step(ctx, vault, records); err != nil {
			return false, errors.Join(err, u.state.WriteRecords(ctx, p.id, records), u.writeFailures(ctx, p))
		}
		isRetry = isRetry || retry
	}
	records, isInternalRetry, err := u.sendInternal(ctx, p, vault, records, found.Internal)
	if err != nil {
		return false, err
	}
	if found.InternalErr != nil {
		p.failed = append(p.failed, found.InternalErr)
	}
	isRetry = isRetry || isInternalRetry
	return isRetry, errors.Join(u.state.WriteRecords(ctx, p.id, records), u.writeFailures(ctx, p))
}

func (u *Push) sendInternal(
	ctx context.Context, p *pass, vault transfer.Vault, records []transfer.FileRecord, internal transfer.InternalChanges,
) ([]transfer.FileRecord, bool, error) {
	sent, isRemovalRetry, err := u.sendRemovals(ctx, p, vault, records, internal.Removals)
	isRetry := false
	if err == nil {
		sent, isRetry, err = u.files.send(ctx, p, vault, sent, internal.Changes)
	}
	if err != nil {
		p.failed = append(p.failed, err)
	}
	return sent, isRemovalRetry || isRetry, ctx.Err()
}

func splitInternal(changes []transfer.Change) (notes, internal []transfer.Change) {
	for _, change := range changes {
		if transfer.IsInternal(change.Path) {
			internal = append(internal, change)
			continue
		}
		notes = append(notes, change)
	}
	return notes, internal
}

func hasWork(changes []transfer.Change, moves []transfer.Move, removals []transfer.FileRecord) bool {
	return len(changes)+len(moves)+len(removals) > 0
}

func withoutMoved(changes []transfer.Change, moves []transfer.Move) []transfer.Change {
	return slices.DeleteFunc(slices.Clone(changes), func(change transfer.Change) bool {
		return slices.ContainsFunc(moves, func(move transfer.Move) bool { return move.To == change.Path })
	})
}

func (u *Push) checkRemovals(ctx context.Context, id domain.VaultID, removals []transfer.FileRecord, tracked int) ([]transfer.FileRecord, transfer.Verdict, error) {
	candidates := make([]transfer.Removal, len(removals))
	for i, record := range removals {
		candidates[i] = transfer.Removal{FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, RevID: nil}
	}
	verdict, err := u.guard.Execute(ctx, transfer.GuardInput{Vault: id, Direction: transfer.DirectionSend, Candidates: candidates, Tracked: tracked})
	return removals, verdict, err
}

func (u *Push) restore(ctx context.Context, id domain.VaultID, records, removals []transfer.FileRecord) error {
	kept := slices.DeleteFunc(slices.Clone(records), func(one transfer.FileRecord) bool {
		return slices.ContainsFunc(removals, func(gone transfer.FileRecord) bool { return bytes.Equal(gone.FileID, one.FileID) })
	})
	err := u.state.UpdateLink(ctx, id, func(link *vaultlink.Link) error {
		link.ServerSeq = 0
		return nil
	})
	if err != nil {
		return err
	}
	return u.state.WriteRecords(ctx, id, kept)
}

func (u *Push) sendMoves(ctx context.Context, p *pass, vault transfer.Vault, records []transfer.FileRecord, moves []transfer.Move) ([]transfer.FileRecord, bool, error) {
	if len(moves) == 0 {
		return records, false, nil
	}
	outcomes, err := u.move.Execute(ctx, ports.MoveInput{Vault: vault, Moves: moves, Shares: p.shares})
	if err != nil {
		return records, false, err
	}
	p.markStaleEpoch(outcomes)
	return p.apply(records, outcomes), hasMismatch(outcomes), nil
}

func (u *Push) sendRemovals(ctx context.Context, p *pass, vault transfer.Vault, records, removals []transfer.FileRecord) ([]transfer.FileRecord, bool, error) {
	if len(removals) == 0 {
		return records, false, nil
	}
	outcomes, err := u.remove.Execute(ctx, transfer.RemoveInput{Vault: vault, Records: removals})
	if err != nil {
		return records, false, err
	}
	p.markStaleEpoch(outcomes)
	isRetry := false
	for _, outcome := range outcomes {
		p.isAccepted = p.isAccepted || outcome.Status == transfer.Committed
		if outcome.Status == transfer.Committed || isRemoved(outcome) {
			records = slices.DeleteFunc(records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, outcome.FileID) })
			continue
		}
		isRetry = isRetry || outcome.Status == transfer.ParentMismatch || outcome.Status == transfer.PathTaken
	}
	return records, isRetry, u.keepRemoved(ctx, p.id, outcomes)
}

func (u *Push) keepRemoved(ctx context.Context, id domain.VaultID, outcomes []ports.CommitOutcome) error {
	var removed []vaultlink.RemovedFile
	for _, outcome := range outcomes {
		if outcome.Status == transfer.Committed && !transfer.IsInternal(outcome.Path) {
			removed = append(removed, vaultlink.CreateRemovedFile(outcome.FileID, outcome.Path, outcome.RevID, outcome.Record.Version+1, u.files.clock.Now()))
		}
	}
	if len(removed) == 0 {
		return nil
	}
	return u.state.UpdateLink(ctx, id, func(link *vaultlink.Link) error {
		for _, one := range removed {
			link.AddRemoved(one)
		}
		return nil
	})
}

func (u *Push) writeFailures(ctx context.Context, p *pass) error {
	if slices.Equal(p.failures, p.kept) {
		return nil
	}
	return u.state.UpdateLink(ctx, p.id, func(link *vaultlink.Link) error {
		link.UploadFailures = p.failures
		p.kept = p.failures
		return nil
	})
}

func isRemoved(outcome ports.CommitOutcome) bool {
	return outcome.Status == transfer.ParentMismatch && outcome.Head != nil && outcome.Head.Revision != nil && outcome.Head.Revision.IsDeleted
}

func hasMismatch(outcomes []ports.CommitOutcome) bool {
	return slices.ContainsFunc(outcomes, func(o ports.CommitOutcome) bool {
		return o.Status == transfer.ParentMismatch || o.Status == transfer.PathTaken
	})
}

func setRecord(records []transfer.FileRecord, record transfer.FileRecord) []transfer.FileRecord {
	at := slices.IndexFunc(records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, record.FileID) })
	if at < 0 {
		return append(records, record)
	}
	records[at] = record
	return records
}

func openVault(ctx context.Context, links ports.Links, sealer vaultlink.Sealer, id domain.VaultID) (transfer.Vault, error) {
	link, err := links.ReadLink(ctx, id)
	if err != nil {
		return transfer.Vault{}, err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return transfer.Vault{}, err
	}
	keys, err := vaultlink.OpenKeys(ctx, sealer, link)
	if err != nil {
		return transfer.Vault{}, err
	}
	vault := transfer.Vault{ID: remote, Key: [32]byte(keys[0].Key), Later: nil}
	for _, key := range keys[1:] {
		vault.Later = append(vault.Later, transfer.EpochKey{Epoch: key.Epoch, Key: [32]byte(key.Key)})
	}
	return vault, nil
}
