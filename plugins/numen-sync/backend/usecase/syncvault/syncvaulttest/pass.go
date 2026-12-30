// Package syncvaulttest holds the fakes of the steps and the stores of a pass over a synced vault and of the sync
// loop, for the tests of the use cases of the pass.
package syncvaulttest

import (
	"context"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Sweep sweeps the staged downloads of a vault and counts the sweeps.
type Sweep struct {
	Calls int
	Err   error
}

func (f *Sweep) Sweep(ctx context.Context, _ domain.VaultID) error {
	_ = ctx
	f.Calls++
	return f.Err
}

// Pauses reports whether a vault has a pause before many removals.
type Pauses struct {
	Paused bool
	Err    error
}

func (f *Pauses) HasPending(ctx context.Context, _ domain.VaultID) (bool, error) {
	_ = ctx
	return f.Paused, f.Err
}

// Pull records the pulls and answers with Answer, or with Result and Err.
type Pull struct {
	Calls  []ports.PullInput
	Answer func(call int, in ports.PullInput) (restore.PullResult, error)
	Result restore.PullResult
	Err    error
}

func (f *Pull) Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, error) {
	_ = ctx
	f.Calls = append(f.Calls, in)
	if f.Answer != nil {
		return f.Answer(len(f.Calls), in)
	}
	return f.Result, f.Err
}

// FileList records the times the list of the files was stated complete at, and answers with Err.
type FileList struct {
	Times []time.Time
	Err   error
}

func (f *FileList) Execute(ctx context.Context, _ domain.VaultID, at time.Time) error {
	_ = ctx
	f.Times = append(f.Times, at)
	return f.Err
}

// Scan records the scans and lists Changes and Sightings.
type Scan struct {
	Inputs    []transfer.ScanInput
	Changes   []transfer.Change
	Sightings map[string]note.FileSnapshot
	Err       error
}

func (f *Scan) Execute(ctx context.Context, in transfer.ScanInput) ([]transfer.Change, map[string]note.FileSnapshot, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	return f.Changes, f.Sightings, f.Err
}

// Detect records the detections and finds Scan.
type Detect struct {
	Inputs    []transfer.ScanInput
	Sightings []map[string]note.FileSnapshot
	Scan      transfer.Scan
	Err       error
}

func (f *Detect) Execute(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) (transfer.Scan, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	f.Sightings = append(f.Sightings, seen)
	return f.Scan, f.Err
}

// Move records the moves it commits and answers with Outcomes.
type Move struct {
	Inputs   []ports.MoveInput
	Outcomes []ports.CommitOutcome
	Err      error
}

func (f *Move) Execute(ctx context.Context, in ports.MoveInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	return f.Outcomes, f.Err
}

// Remove records the removals it commits and answers with Outcomes.
type Remove struct {
	Inputs   []transfer.RemoveInput
	Outcomes []ports.CommitOutcome
	Err      error
}

func (f *Remove) Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	return f.Outcomes, f.Err
}

// Guard records what it guards and answers with Verdict, Go when unset.
type Guard struct {
	Inputs  []transfer.GuardInput
	Verdict transfer.Verdict
	Err     error
}

func (f *Guard) Execute(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	if f.Verdict == 0 {
		return transfer.Go, f.Err
	}
	return f.Verdict, f.Err
}

// Commit records the commits and answers with Answer, or with Outcomes and Err.
type Commit struct {
	Inputs   []ports.CommitInput
	Answer   func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error)
	Outcomes []ports.CommitOutcome
	Err      error
}

func (f *Commit) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.Inputs = append(f.Inputs, in)
	if f.Answer != nil {
		return f.Answer(len(f.Calls()), in)
	}
	return f.Outcomes, f.Err
}

// Calls returns the commits so far.
func (f *Commit) Calls() []ports.CommitInput { return f.Inputs }

// Subscription reads State as the subscription of the account.
type Subscription struct {
	State subscriptiondomain.State
	Err   error
}

func (f *Subscription) Execute(ctx context.Context) (subscriptiondomain.State, error) {
	_ = ctx
	return f.State, f.Err
}

// AccountRecover is the recovery of the account in tests: it returns Err and keeps the number of calls in Calls.
type AccountRecover struct {
	Calls int
	Err   error
}

func (f *AccountRecover) Execute(ctx context.Context) error {
	_ = ctx
	f.Calls++
	return f.Err
}

// VaultRecover is the recovery of a vault in tests: it returns Err and keeps the number of calls in Calls.
type VaultRecover struct {
	Calls int
	Err   error
}

func (f *VaultRecover) Execute(ctx context.Context, _ domain.VaultID) error {
	_ = ctx
	f.Calls++
	return f.Err
}

// SharesReader counts the reads of the shares and returns Shares.
type SharesReader struct {
	Calls  int
	Shares []share.Root
	Err    error
}

func (f *SharesReader) Execute(ctx context.Context, _ domain.VaultID) ([]share.Root, error) {
	_ = ctx
	f.Calls++
	return f.Shares, f.Err
}

// Rewrap records the shares whose files it rewraps.
type Rewrap struct {
	Roots []share.Root
	Err   error
}

func (f *Rewrap) Execute(ctx context.Context, _ domain.VaultID, root share.Root) error {
	_ = ctx
	f.Roots = append(f.Roots, root)
	return f.Err
}

// Rotate records the shares whose keys it rotates.
type Rotate struct {
	Roots []share.Root
	Err   error
}

func (f *Rotate) Execute(ctx context.Context, _ domain.VaultID, root share.Root) (bool, error) {
	_ = ctx
	f.Roots = append(f.Roots, root)
	return f.Err == nil, f.Err
}

// State keeps the link and the records of one vault in memory.
type State struct {
	Link         vaultlink.Link
	Records      []transfer.FileRecord
	Written      [][]transfer.FileRecord
	UpdateCalls  int
	ReadLinkErr  error
	ReadRecsErr  error
	WriteRecsErr error
	UpdateErr    error
	WriteFailAt  int
}

func (f *State) ReadLink(ctx context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	_ = ctx
	return f.Link, f.ReadLinkErr
}

func (f *State) WriteLink(ctx context.Context, _ domain.VaultID, link vaultlink.Link) error {
	_ = ctx
	f.Link = link
	return nil
}

func (f *State) UpdateLink(ctx context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	_ = ctx
	f.UpdateCalls++
	if f.UpdateErr != nil {
		return f.UpdateErr
	}
	return change(&f.Link)
}

func (f *State) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	_ = ctx
	return slices.Clone(f.Records), f.ReadRecsErr
}

func (f *State) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	_ = ctx
	f.Written = append(f.Written, slices.Clone(records))
	if f.WriteFailAt > 0 && len(f.Written) == f.WriteFailAt {
		return f.WriteRecsErr
	}
	if f.WriteFailAt == 0 && f.WriteRecsErr != nil {
		return f.WriteRecsErr
	}
	f.Records = slices.Clone(records)
	return nil
}

// Progress keeps the statuses of the passes in memory.
type Progress struct {
	Statuses []ports.Status
	WriteErr error
}

func (f *Progress) ReadStatus(ctx context.Context, _ domain.VaultID) (ports.Status, error) {
	_ = ctx
	if len(f.Statuses) == 0 {
		return ports.Status{}, nil
	}
	return f.Statuses[len(f.Statuses)-1], nil
}

func (f *Progress) WriteStatus(ctx context.Context, _ domain.VaultID, status ports.Status) error {
	_ = ctx
	f.Statuses = append(f.Statuses, status)
	return f.WriteErr
}

func (f *Progress) ReadSightings(ctx context.Context, _ domain.VaultID) (map[string]note.FileSnapshot, error) {
	_ = ctx
	return nil, nil
}

func (f *Progress) WriteSightings(ctx context.Context, _ domain.VaultID, _ map[string]note.FileSnapshot) error {
	_ = ctx
	return nil
}

// Health keeps the reported warnings by key.
type Health struct {
	Reported  map[string]health.Item
	Cleared   []string
	ReportErr error
	ClearErr  error
}

// NewHealth returns a Health with no warning.
func NewHealth() *Health {
	return &Health{Reported: map[string]health.Item{}, Cleared: nil, ReportErr: nil, ClearErr: nil}
}

func (f *Health) Report(ctx context.Context, item health.Item) error {
	_ = ctx
	if f.ReportErr != nil {
		return f.ReportErr
	}
	f.Reported[item.Key] = item
	return nil
}

func (f *Health) Clear(ctx context.Context, key string) error {
	_ = ctx
	if f.ClearErr != nil {
		return f.ClearErr
	}
	f.Cleared = append(f.Cleared, key)
	delete(f.Reported, key)
	return nil
}

// Clock is a clock whose time is Time.
type Clock struct {
	Time time.Time
}

func (f *Clock) Now() time.Time { return f.Time }

func (f *Clock) Wait(ctx context.Context, _ time.Duration) error {
	_ = ctx
	return nil
}

// Crypto seals and opens data as it is.
type Crypto struct {
	OpenErr error
}

func (f *Crypto) SealData(ctx context.Context, _, plain []byte) ([]byte, error) {
	_ = ctx
	return slices.Clone(plain), nil
}

func (f *Crypto) OpenData(ctx context.Context, _, sealed []byte) ([]byte, error) {
	_ = ctx
	if f.OpenErr != nil {
		return nil, f.OpenErr
	}
	return slices.Clone(sealed), nil
}

// Host gives Files and Transfers for every vault.
type Host struct {
	Files     *HostFiles
	Transfers *HostTransfers
}

func (f *Host) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	_ = ctx
	return nil, nil
}

func (f *Host) GetFiles(_ domain.VaultID) ports.Files         { return f.Files }
func (f *Host) GetAbsent(_ domain.VaultID) ports.Absent       { return nil }
func (f *Host) GetTransfers(_ domain.VaultID) ports.Transfers { return f.Transfers }
func (f *Host) Store(_ domain.VaultID) ports.Store            { return nil }

// HostFiles states the files of Stats.
type HostFiles struct {
	Stats   map[string]domain.FileStat
	StatErr map[string]error
}

func (f *HostFiles) StatFile(ctx context.Context, filePath string) (domain.FileStat, error) {
	_ = ctx
	if err, isSet := f.StatErr[filePath]; isSet {
		return domain.FileStat{}, err
	}
	stat, isFound := f.Stats[filePath]
	if !isFound {
		return domain.FileStat{}, host.ErrNotExist
	}
	return stat, nil
}

func (f *HostFiles) Read(ctx context.Context, _ string) ([]byte, domain.FileStat, error) {
	_ = ctx
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *HostFiles) Write(ctx context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	_ = ctx
	return domain.FileStat{}, nil
}

func (f *HostFiles) Create(ctx context.Context, _ string, _ []byte) error {
	_ = ctx
	return nil
}

func (f *HostFiles) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	_ = ctx
	return host.FileChangePage{}, nil
}

// HostTransfers reads the files of Ranges.
type HostTransfers struct {
	Ranges  map[string]host.ByteRange
	ReadErr map[string]error
}

func (f *HostTransfers) ReadBytes(ctx context.Context, filePath string, _, _ int64) (host.ByteRange, error) {
	_ = ctx
	if err, isSet := f.ReadErr[filePath]; isSet {
		return host.ByteRange{}, err
	}
	part, isFound := f.Ranges[filePath]
	if !isFound {
		return host.ByteRange{}, host.ErrNotExist
	}
	return part, nil
}

func (f *HostTransfers) MoveFile(ctx context.Context, _, _ string, _ *domain.FileStat) (host.MoveFileResult, error) {
	_ = ctx
	return host.MoveFileResult{}, nil
}

func (f *HostTransfers) RemoveFile(ctx context.Context, _ string, _ *domain.FileStat) (host.RemoveFileResult, error) {
	_ = ctx
	return host.RemoveFileResult{}, nil
}

func (f *HostTransfers) PlaceFile(ctx context.Context, _, _, _ string, _ *domain.FileStat) (domain.FileStat, error) {
	_ = ctx
	return domain.FileStat{}, nil
}

// Epochs returns ID as the restore id of the server.
type Epochs struct {
	ID  []byte
	Err error
}

func (f *Epochs) GetRestoreID(ctx context.Context) ([]byte, error) {
	_ = ctx
	return f.ID, f.Err
}

// UnrestoredStore keeps the files a restore left behind in memory.
type UnrestoredStore struct {
	Files   []restore.UnrestoredFile
	ReadErr error
	Writes  int
}

func (u *UnrestoredStore) ReadUnrestoredFiles(context.Context, domain.VaultID) ([]restore.UnrestoredFile, error) {
	return slices.Clone(u.Files), u.ReadErr
}

func (u *UnrestoredStore) WriteUnrestoredFiles(_ context.Context, _ domain.VaultID, files []restore.UnrestoredFile) error {
	u.Writes++
	u.Files = slices.Clone(files)
	return nil
}

// VaultKey is the rotation of the key of a vault in tests: Answer gives the state for each call, counted from 1, and
// Fresh keeps whether each call asked the snapshot for fresh reads. Without Answer the key is current.
type VaultKey struct {
	Answer func(call int) (ports.VaultKeyState, error)
	Fresh  []bool
}

func (f *VaultKey) RotateVault(ctx context.Context, _ domain.VaultID) (ports.VaultKeyState, error) {
	f.Fresh = append(f.Fresh, ports.IsFreshAsked(ctx))
	if f.Answer == nil {
		return ports.VaultKeyState{IsChanged: false, IsPending: false}, nil
	}
	return f.Answer(len(f.Fresh))
}
