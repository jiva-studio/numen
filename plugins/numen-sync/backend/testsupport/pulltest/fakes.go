// Package pulltest builds the pieces of one pull over fakes of the host, the server and the state, for the tests of
// the packages of the pull.
package pulltest

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// PageCheck is the arguments one call of CheckPage received.
type PageCheck struct {
	Pages   int
	Since   uint64
	Next    uint64
	HasMore bool
}

// Format signs revisions by a hash of their fields and accepts every signature unless told otherwise.
type Format struct {
	CheckErr     error
	IsVerified   bool
	CheckPageErr error
	PageChecks   []PageCheck
}

func (f *Format) CheckRevision(_ *note.Revision) error { return f.CheckErr }

func (f *Format) GetRevisionID(rev *note.Revision) [32]byte {
	var buf []byte
	buf = append(buf, rev.VaultID...)
	buf = append(buf, rev.FileID...)
	buf = binary.BigEndian.AppendUint64(buf, rev.FileVersion)
	buf = append(buf, rev.BlobID...)
	if rev.IsDeleted {
		buf = append(buf, 1)
	}
	return sha256.Sum256(buf)
}

func (f *Format) GetRevisionMessage(rev *note.Revision) []byte { return rev.FileID }

func (f *Format) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.PageChecks = append(f.PageChecks, PageCheck{Pages: pages, Since: since, Next: next, HasMore: hasMore})
	return f.CheckPageErr
}

func (f *Format) VerifySignature(_, _, _ []byte) bool { return f.IsVerified }

// Opener returns a blob as its plain text, or Err.
type Opener struct {
	Err error
}

func (f *Opener) Open(_ [32]byte, _ [16]byte, blob []byte) ([]byte, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	return blob, nil
}

// Crypto seals by a prefix and opens by copying.
type Crypto struct {
	SealCalls int
	SealErr   error
	OpenErr   error
}

func (f *Crypto) SealData(_ context.Context, _, plain []byte) ([]byte, error) {
	f.SealCalls++
	if f.SealErr != nil {
		return nil, f.SealErr
	}
	return append([]byte("sealed:"), plain...), nil
}

func (f *Crypto) OpenData(_ context.Context, _, sealed []byte) ([]byte, error) {
	if f.OpenErr != nil {
		return nil, f.OpenErr
	}
	return slices.Clone(sealed), nil
}

// Files is the files of a vault by path.
type Files struct {
	Stats     map[string]domain.FileStat
	StatErr   map[string]error
	Created   map[string][]byte
	Written   map[string][]byte
	CreateErr error
	WriteErr  error
}

func (f *Files) StatFile(_ context.Context, filePath string) (domain.FileStat, error) {
	if err, isSet := f.StatErr[filePath]; isSet {
		return domain.FileStat{}, err
	}
	stat, isFound := f.Stats[filePath]
	if !isFound {
		return domain.FileStat{}, host.ErrNotExist
	}
	return stat, nil
}

func (f *Files) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *Files) Write(_ context.Context, filePath string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	if f.WriteErr != nil {
		return domain.FileStat{}, f.WriteErr
	}
	f.Written[filePath] = slices.Clone(content)
	stat := domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)}
	f.Stats[filePath] = stat
	return stat, nil
}

func (f *Files) Create(_ context.Context, filePath string, content []byte) error {
	if f.CreateErr != nil {
		return f.CreateErr
	}
	f.Created[filePath] = slices.Clone(content)
	f.Stats[filePath] = domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)}
	return nil
}

func (f *Files) ListFileChanges(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

// Move is one call of MoveFile.
type Move struct {
	From     string
	To       string
	Baseline *domain.FileStat
}

// Removal is one call of RemoveFile.
type Removal struct {
	Path     string
	Baseline *domain.FileStat
}

// Transfers records the moves, removals and placements and answers with the errors set.
type Transfers struct {
	Moves     []Move
	Removals  []Removal
	Placed    []string
	MoveErr   error
	RemoveErr error
	PlaceErr  error
}

func (f *Transfers) ReadBytes(_ context.Context, _ string, _, _ int64) (host.ByteRange, error) {
	return host.ByteRange{}, host.ErrNotExist
}

func (f *Transfers) MoveFile(_ context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error) {
	f.Moves = append(f.Moves, Move{From: from, To: to, Baseline: copyStat(baseline)})
	if f.MoveErr != nil {
		return host.MoveFileResult{}, f.MoveErr
	}
	return host.MoveFileResult{Count: 1}, nil
}

func (f *Transfers) RemoveFile(_ context.Context, filePath string, baseline *domain.FileStat) (host.RemoveFileResult, error) {
	f.Removals = append(f.Removals, Removal{Path: filePath, Baseline: copyStat(baseline)})
	if f.RemoveErr != nil {
		return host.RemoveFileResult{}, f.RemoveErr
	}
	return host.RemoveFileResult{Count: 1}, nil
}

func (f *Transfers) PlaceFile(_ context.Context, _, filePath, _ string, _ *domain.FileStat) (domain.FileStat, error) {
	f.Placed = append(f.Placed, filePath)
	if f.PlaceErr != nil {
		return domain.FileStat{}, f.PlaceErr
	}
	return domain.FileStat{Path: filePath}, nil
}

func copyStat(stat *domain.FileStat) *domain.FileStat {
	if stat == nil {
		return nil
	}
	one := *stat
	return &one
}

// Absent is the files the vault lists without their content.
type Absent struct {
	Listed   []host.AbsentFile
	Put      []host.AbsentFile
	ListErr  error
	PutErr   error
	EvictErr error
	// CompletedAt is the times the list was stated complete at.
	CompletedAt []time.Time
}

func (f *Absent) PutAbsentFiles(_ context.Context, files []host.AbsentFile) error {
	if f.PutErr != nil {
		return f.PutErr
	}
	f.Put = append(f.Put, files...)
	f.Listed = append(f.Listed, files...)
	return nil
}

func (f *Absent) ListAbsentFiles(_ context.Context) ([]host.AbsentFile, error) {
	if f.ListErr != nil {
		return nil, f.ListErr
	}
	return slices.Clone(f.Listed), nil
}

func (f *Absent) FillFile(_ context.Context, _, _ string) error { return nil }

func (f *Absent) EvictFile(_ context.Context, _, _ string) error { return f.EvictErr }

func (f *Absent) CompleteAbsentFiles(_ context.Context, at time.Time) error {
	f.CompletedAt = append(f.CompletedAt, at)
	return nil
}

// Host is one vault over the fakes.
type Host struct {
	Files     *Files
	Transfers *Transfers
	Absent    *Absent
}

func (f *Host) GetVaults(_ context.Context) ([]domain.Vault, error) { return nil, nil }

func (f *Host) GetFiles(_ domain.VaultID) ports.Files { return f.Files }

func (f *Host) GetAbsent(_ domain.VaultID) ports.Absent { return f.Absent }

func (f *Host) GetTransfers(_ domain.VaultID) ports.Transfers { return f.Transfers }

func (f *Host) Store(_ domain.VaultID) ports.Store { return nil }

// State keeps the link, the records and the files waiting for a restore of one vault.
type State struct {
	Link              vaultlink.Link
	Records           []transfer.FileRecord
	Unrestored        []restore.UnrestoredFile
	ReadLinkErr       error
	ReadRecordsErr    error
	WriteRecordsErr   error
	UpdateLinkErr     error
	UpdateLinkCalls   int
	WriteRecordsCalls int
}

func (f *State) ReadLink(_ context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	if f.ReadLinkErr != nil {
		return vaultlink.Link{}, f.ReadLinkErr
	}
	return f.Link, nil
}

func (f *State) WriteLink(_ context.Context, _ domain.VaultID, link vaultlink.Link) error {
	f.Link = link
	return nil
}

func (f *State) UpdateLink(_ context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	f.UpdateLinkCalls++
	if f.UpdateLinkErr != nil {
		return f.UpdateLinkErr
	}
	return change(&f.Link)
}

func (f *State) ReadRecords(_ context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	if f.ReadRecordsErr != nil {
		return nil, f.ReadRecordsErr
	}
	return slices.Clone(f.Records), nil
}

func (f *State) WriteRecords(_ context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.WriteRecordsCalls++
	if f.WriteRecordsErr != nil {
		return f.WriteRecordsErr
	}
	f.Records = slices.Clone(records)
	return nil
}

func (f *State) ReadUnrestoredFiles(_ context.Context, _ domain.VaultID) ([]restore.UnrestoredFile, error) {
	return slices.Clone(f.Unrestored), nil
}

func (f *State) WriteUnrestoredFiles(_ context.Context, _ domain.VaultID, files []restore.UnrestoredFile) error {
	f.Unrestored = slices.Clone(files)
	return nil
}

// Downloads stages a download under a fixed name and records what it forgot and discarded.
type Downloads struct {
	Inputs     []transfer.DownloadInput
	Staged     map[string][]byte
	Pending    int64
	Moved      int64
	mu         sync.Mutex
	Forgot     [][]byte
	Discarded  [][]byte
	ExecuteErr error
	ForgetErr  error
	DiscardErr error
	SweepErr   error
	SweepCalls int
}

func (f *Downloads) Execute(_ context.Context, in transfer.DownloadInput) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Inputs = append(f.Inputs, in)
	if f.ExecuteErr != nil {
		return "", f.ExecuteErr
	}
	return "staged.part", nil
}

func (f *Downloads) AddPendingBytes(_ domain.VaultID, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Pending += n
}

func (f *Downloads) AddMovedBytes(_ domain.VaultID, n int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Moved += n
}

// StagePlain keeps the plain bytes by the hex of the file id and returns the staged name.
func (f *Downloads) StagePlain(_ context.Context, _ domain.VaultID, fileID, plain []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Staged == nil {
		f.Staged = map[string][]byte{}
	}
	f.Staged[hex.EncodeToString(fileID)] = slices.Clone(plain)
	return "staged.part", nil
}

func (f *Downloads) Forget(_ context.Context, _ domain.VaultID, fileID []byte) error {
	f.Forgot = append(f.Forgot, slices.Clone(fileID))
	return f.ForgetErr
}

func (f *Downloads) Discard(_ context.Context, _ domain.VaultID, fileID []byte) error {
	f.Discarded = append(f.Discarded, slices.Clone(fileID))
	return f.DiscardErr
}

func (f *Downloads) Sweep(_ context.Context, _ domain.VaultID) error {
	f.SweepCalls++
	return f.SweepErr
}

// Conflicts answers every conflict with Outcome or Err.
type Conflicts struct {
	Inputs  []ports.ConflictInput
	Outcome ports.ConflictOutcome
	Err     error
}

func (f *Conflicts) Execute(_ context.Context, in ports.ConflictInput) (ports.ConflictOutcome, error) {
	f.Inputs = append(f.Inputs, in)
	if f.Err != nil {
		return ports.ConflictOutcome{}, f.Err
	}
	return f.Outcome, nil
}

// Clock returns Time as the current time.
type Clock struct {
	Time time.Time
}

func (f *Clock) Now() time.Time { return f.Time }

func (f *Clock) Wait(_ context.Context, _ time.Duration) error { return nil }

// Health keeps the items reported and the keys cleared.
type Health struct {
	Reported  map[string]health.Item
	Cleared   []string
	Warned    []error
	ReportErr error
	ClearErr  error
}

func (f *Health) Warn(_ string, err error) { f.Warned = append(f.Warned, err) }

func (f *Health) Report(_ context.Context, item health.Item) error {
	if f.ReportErr != nil {
		return f.ReportErr
	}
	f.Reported[item.Key] = item
	return nil
}

func (f *Health) Clear(_ context.Context, key string) error {
	if f.ClearErr != nil {
		return f.ClearErr
	}
	f.Cleared = append(f.Cleared, key)
	delete(f.Reported, key)
	return nil
}

// Revisions serves Pages in order and fails the calls set in Errs.
type Revisions struct {
	Pages []note.RevisionPage
	Errs  map[int]error
	Since []uint64
	Calls int
}

func (f *Revisions) GetPage(_ context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	at := f.Calls
	f.Calls++
	f.Since = append(f.Since, since)
	if err, isSet := f.Errs[at]; isSet {
		return note.RevisionPage{}, err
	}
	if at < len(f.Pages) {
		return f.Pages[at], nil
	}
	return note.RevisionPage{}, nil
}

// Guard answers Verdict, Go when unset, or Err.
type Guard struct {
	Verdict transfer.Verdict
	Err     error
	Inputs  []transfer.GuardInput
}

func (f *Guard) Execute(_ context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	f.Inputs = append(f.Inputs, in)
	if f.Err != nil {
		return 0, f.Err
	}
	if f.Verdict == 0 {
		return transfer.Go, nil
	}
	return f.Verdict, nil
}

// Moves answers with the files moved on this device, the new path of each by the path of its record, or Err.
type Moves struct {
	Paths map[string]string
	Err   error
	Calls int
}

func (f *Moves) Execute(_ context.Context, _ domain.VaultID, records []transfer.FileRecord) ([]transfer.Move, error) {
	f.Calls++
	var moves []transfer.Move
	for _, record := range records {
		if to, isMoved := f.Paths[record.Path]; isMoved {
			moves = append(moves, transfer.Move{Record: record, To: to})
		}
	}
	return moves, f.Err
}
