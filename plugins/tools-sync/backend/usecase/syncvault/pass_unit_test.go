package syncvault

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type fakeSweep struct {
	calls int
	err   error
}

func (f *fakeSweep) Sweep(ctx context.Context, _ domain.VaultID) error {
	_ = ctx
	f.calls++
	return f.err
}

type fakePauses struct {
	paused bool
	err    error
}

func (f *fakePauses) HasPending(ctx context.Context, _ domain.VaultID) (bool, error) {
	_ = ctx
	return f.paused, f.err
}

type fakePull struct {
	calls  []ports.PullInput
	fn     func(call int, in ports.PullInput) (restore.PullResult, error)
	result restore.PullResult
	err    error
}

func (f *fakePull) Execute(ctx context.Context, in ports.PullInput) (restore.PullResult, error) {
	_ = ctx
	f.calls = append(f.calls, in)
	if f.fn != nil {
		return f.fn(len(f.calls), in)
	}
	return f.result, f.err
}

type fakeScan struct {
	inputs  []transfer.ScanInput
	changes []transfer.Change
	err     error
}

func (f *fakeScan) Execute(ctx context.Context, in transfer.ScanInput) ([]transfer.Change, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	return f.changes, f.err
}

type fakeDetect struct {
	inputs []transfer.ScanInput
	scan   transfer.Scan
	err    error
}

func (f *fakeDetect) Execute(ctx context.Context, in transfer.ScanInput) (transfer.Scan, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	return f.scan, f.err
}

type fakeMove struct {
	inputs   []ports.MoveInput
	outcomes []ports.CommitOutcome
	err      error
}

func (f *fakeMove) Execute(ctx context.Context, in ports.MoveInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	return f.outcomes, f.err
}

type fakeRemove struct {
	inputs   []transfer.RemoveInput
	outcomes []ports.CommitOutcome
	err      error
}

func (f *fakeRemove) Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	return f.outcomes, f.err
}

type fakeGuard struct {
	inputs  []transfer.GuardInput
	verdict transfer.Verdict
	err     error
}

func (f *fakeGuard) Execute(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	if f.verdict == 0 {
		return transfer.Go, f.err
	}
	return f.verdict, f.err
}

type fakeCommit struct {
	inputs   []ports.CommitInput
	fn       func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error)
	outcomes []ports.CommitOutcome
	err      error
}

func (f *fakeCommit) Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	_ = ctx
	f.inputs = append(f.inputs, in)
	if f.fn != nil {
		return f.fn(len(f.calls()), in)
	}
	return f.outcomes, f.err
}

func (f *fakeCommit) calls() []ports.CommitInput { return f.inputs }

type fakeSubscription struct {
	state subscriptiondomain.State
	err   error
}

func (f *fakeSubscription) Execute(ctx context.Context) (subscriptiondomain.State, error) {
	_ = ctx
	return f.state, f.err
}

type fakeAccountRecover struct {
	calls int
	err   error
}

func (f *fakeAccountRecover) Execute(ctx context.Context) error {
	_ = ctx
	f.calls++
	return f.err
}

type fakeVaultRecover struct {
	calls int
	err   error
}

func (f *fakeVaultRecover) Execute(ctx context.Context, _ domain.VaultID) error {
	_ = ctx
	f.calls++
	return f.err
}

type fakeSharesReader struct {
	calls  int
	shares []share.Root
	err    error
}

func (f *fakeSharesReader) Execute(ctx context.Context, _ domain.VaultID) ([]share.Root, error) {
	_ = ctx
	f.calls++
	return f.shares, f.err
}

type fakeRewrap struct {
	roots []share.Root
	err   error
}

func (f *fakeRewrap) Execute(ctx context.Context, _ domain.VaultID, root share.Root) error {
	_ = ctx
	f.roots = append(f.roots, root)
	return f.err
}

type fakeState struct {
	link         vaultlink.Link
	records      []transfer.FileRecord
	written      [][]transfer.FileRecord
	updateCalls  int
	readLinkErr  error
	readRecsErr  error
	writeRecsErr error
	updateErr    error
	writeFailAt  int
}

func (f *fakeState) ReadLink(ctx context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	_ = ctx
	return f.link, f.readLinkErr
}

func (f *fakeState) WriteLink(ctx context.Context, _ domain.VaultID, link vaultlink.Link) error {
	_ = ctx
	f.link = link
	return nil
}

func (f *fakeState) UpdateLink(ctx context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	_ = ctx
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}
	return change(&f.link)
}

func (f *fakeState) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	_ = ctx
	return slices.Clone(f.records), f.readRecsErr
}

func (f *fakeState) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	_ = ctx
	f.written = append(f.written, slices.Clone(records))
	if f.writeFailAt > 0 && len(f.written) == f.writeFailAt {
		return f.writeRecsErr
	}
	if f.writeFailAt == 0 && f.writeRecsErr != nil {
		return f.writeRecsErr
	}
	f.records = slices.Clone(records)
	return nil
}

type fakeProgress struct {
	statuses []ports.Status
	writeErr error
}

func (f *fakeProgress) ReadStatus(ctx context.Context, _ domain.VaultID) (ports.Status, error) {
	_ = ctx
	if len(f.statuses) == 0 {
		return ports.Status{}, nil
	}
	return f.statuses[len(f.statuses)-1], nil
}

func (f *fakeProgress) WriteStatus(ctx context.Context, _ domain.VaultID, status ports.Status) error {
	_ = ctx
	f.statuses = append(f.statuses, status)
	return f.writeErr
}

func (f *fakeProgress) ReadSightings(ctx context.Context, _ domain.VaultID) (map[string]note.FileSnapshot, error) {
	_ = ctx
	return nil, nil
}

func (f *fakeProgress) WriteSightings(ctx context.Context, _ domain.VaultID, _ map[string]note.FileSnapshot) error {
	_ = ctx
	return nil
}

type fakeHealth struct {
	reported  map[string]health.Item
	cleared   []string
	reportErr error
	clearErr  error
}

func newFakeHealth() *fakeHealth {
	return &fakeHealth{reported: map[string]health.Item{}}
}

func (f *fakeHealth) Report(ctx context.Context, item health.Item) error {
	_ = ctx
	if f.reportErr != nil {
		return f.reportErr
	}
	f.reported[item.Key] = item
	return nil
}

func (f *fakeHealth) Clear(ctx context.Context, key string) error {
	_ = ctx
	if f.clearErr != nil {
		return f.clearErr
	}
	f.cleared = append(f.cleared, key)
	delete(f.reported, key)
	return nil
}

type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time { return f.now }

func (f *fakeClock) Wait(ctx context.Context, _ time.Duration) error {
	_ = ctx
	return nil
}

type fakeCrypto struct {
	openErr error
}

func (f *fakeCrypto) SealData(ctx context.Context, _, plain []byte) ([]byte, error) {
	_ = ctx
	return slices.Clone(plain), nil
}

func (f *fakeCrypto) OpenData(ctx context.Context, _, sealed []byte) ([]byte, error) {
	_ = ctx
	if f.openErr != nil {
		return nil, f.openErr
	}
	return slices.Clone(sealed), nil
}

type fakeHost struct {
	files     *fakeHostFiles
	transfers *fakeHostTransfers
}

func (f *fakeHost) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	_ = ctx
	return nil, nil
}

func (f *fakeHost) GetFiles(_ domain.VaultID) ports.Files         { return f.files }
func (f *fakeHost) GetAbsent(_ domain.VaultID) ports.Absent       { return nil }
func (f *fakeHost) GetTransfers(_ domain.VaultID) ports.Transfers { return f.transfers }
func (f *fakeHost) Store(_ domain.VaultID) ports.Store            { return nil }

type fakeHostFiles struct {
	stats   map[string]domain.FileStat
	statErr map[string]error
}

func (f *fakeHostFiles) StatFile(ctx context.Context, filePath string) (domain.FileStat, error) {
	_ = ctx
	if err, isSet := f.statErr[filePath]; isSet {
		return domain.FileStat{}, err
	}
	stat, isFound := f.stats[filePath]
	if !isFound {
		return domain.FileStat{}, host.ErrNotExist
	}
	return stat, nil
}

func (f *fakeHostFiles) Read(ctx context.Context, _ string) ([]byte, domain.FileStat, error) {
	_ = ctx
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *fakeHostFiles) Write(ctx context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	_ = ctx
	return domain.FileStat{}, nil
}

func (f *fakeHostFiles) Create(ctx context.Context, _ string, _ []byte) error {
	_ = ctx
	return nil
}

func (f *fakeHostFiles) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	_ = ctx
	return host.FileChangePage{}, nil
}

type fakeHostTransfers struct {
	ranges  map[string]host.ByteRange
	readErr map[string]error
}

func (f *fakeHostTransfers) ReadBytes(ctx context.Context, filePath string, _, _ int64) (host.ByteRange, error) {
	_ = ctx
	if err, isSet := f.readErr[filePath]; isSet {
		return host.ByteRange{}, err
	}
	part, isFound := f.ranges[filePath]
	if !isFound {
		return host.ByteRange{}, host.ErrNotExist
	}
	return part, nil
}

func (f *fakeHostTransfers) MoveFile(ctx context.Context, _, _ string, _ *domain.FileStat) (host.MoveFileResult, error) {
	_ = ctx
	return host.MoveFileResult{}, nil
}

func (f *fakeHostTransfers) RemoveFile(ctx context.Context, _ string, _ *domain.FileStat) (host.RemoveFileResult, error) {
	_ = ctx
	return host.RemoveFileResult{}, nil
}

func (f *fakeHostTransfers) PlaceFile(ctx context.Context, _, _, _ string, _ *domain.FileStat) (domain.FileStat, error) {
	_ = ctx
	return domain.FileStat{}, nil
}

type fakeEpochs struct {
	id  []byte
	err error
}

func (f *fakeEpochs) GetRestoreID(ctx context.Context) ([]byte, error) {
	_ = ctx
	return f.id, f.err
}

type passFixture struct {
	p          *pass
	sweep      *fakeSweep
	pauses     *fakePauses
	pull       *fakePull
	scan       *fakeScan
	detect     *fakeDetect
	move       *fakeMove
	remove     *fakeRemove
	guard      *fakeGuard
	commit     *fakeCommit
	sub        *fakeSubscription
	recoverAcc *fakeAccountRecover
	recoverVlt *fakeVaultRecover
	shares     *fakeSharesReader
	rewrap     *fakeRewrap
	state      *fakeState
	progress   *fakeProgress
	health     *fakeHealth
	clock      *fakeClock
	crypto     *fakeCrypto
	files      *fakeHostFiles
	transfers  *fakeHostTransfers
	epochs     *fakeEpochs
	lost       *fakeUnrestored
}

func newPassFixture(t *testing.T) *passFixture {
	t.Helper()
	key0 := bytes.Repeat([]byte{0x11}, 32)
	remoteID := bytes.Repeat([]byte{0xab}, 16)
	now := time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)

	f := &passFixture{
		sweep:      &fakeSweep{},
		pauses:     &fakePauses{},
		pull:       &fakePull{result: restore.PullResult{Verdict: restore.Same}},
		scan:       &fakeScan{},
		detect:     &fakeDetect{},
		move:       &fakeMove{},
		remove:     &fakeRemove{},
		guard:      &fakeGuard{verdict: transfer.Go},
		commit:     &fakeCommit{},
		sub:        &fakeSubscription{state: subscriptiondomain.State{Phase: subscriptiondomain.PhaseReadOnly}},
		recoverAcc: &fakeAccountRecover{},
		recoverVlt: &fakeVaultRecover{},
		shares:     &fakeSharesReader{},
		rewrap:     &fakeRewrap{},
		state: &fakeState{
			link: vaultlink.Link{
				RemoteVaultID: hex.EncodeToString(remoteID),
				SealedKey:     key0,
				ServerSeq:     10,
			},
		},
		progress:  &fakeProgress{},
		health:    newFakeHealth(),
		clock:     &fakeClock{now: now},
		crypto:    &fakeCrypto{},
		files:     &fakeHostFiles{stats: map[string]domain.FileStat{}, statErr: map[string]error{}},
		transfers: &fakeHostTransfers{ranges: map[string]host.ByteRange{}, readErr: map[string]error{}},
		epochs:    &fakeEpochs{},
		lost:      &fakeUnrestored{},
	}

	use := NewSyncVault(
		Deps{
			Crypto:   f.crypto,
			Host:     &fakeHost{files: f.files, transfers: f.transfers},
			State:    f.state,
			Progress: f.progress,
			Health:   f.health,
			Clock:    f.clock,
			Pauses:   f.pauses,
			Restore:  RestoreDeps{Epochs: f.epochs, Unrestored: f.lost},
		},
		Steps{
			Sweep:          f.sweep,
			Pull:           f.pull,
			Scan:           f.scan,
			Detect:         f.detect,
			Move:           f.move,
			Remove:         f.remove,
			Guard:          f.guard,
			Commit:         f.commit,
			Subscription:   f.sub,
			RecoverAccount: f.recoverAcc,
			RecoverVault:   f.recoverVlt,
			Shares:         f.shares,
			Rewrap:         f.rewrap,
		},
	)

	f.p = &pass{
		use:     use,
		id:      domain.VaultID("vault-1"),
		authors: trust.Authors{},
		verdict: restore.Same,
	}
	return f
}

func (f *passFixture) addSmallFile(filePath string, content []byte) {
	f.transfers.ranges[filePath] = host.ByteRange{
		Content: content,
		Stat:    domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)},
	}
}

func TestPassRunStopsOnSweepAndPauseAndPullErrors(t *testing.T) {
	t.Run("sweep error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("sweep failed")
		f.sweep.err = wantErr

		err := f.p.run(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.pull.calls) != 0 {
			t.Errorf("pull calls = %d, want 0", len(f.pull.calls))
		}
	})

	t.Run("pending pause returns nil without pull", func(t *testing.T) {
		f := newPassFixture(t)
		f.pauses.paused = true

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.calls) != 0 {
			t.Errorf("pull calls = %d, want 0", len(f.pull.calls))
		}
	})

	t.Run("pause check error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("pause read failed")
		f.pauses.err = wantErr

		err := f.p.run(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("pull error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("pull failed")
		f.pull.err = wantErr

		err := f.p.run(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.scan.inputs) != 0 {
			t.Errorf("scan calls = %d, want 0", len(f.scan.inputs))
		}
	})

	t.Run("restore went back stops before push", func(t *testing.T) {
		f := newPassFixture(t)
		f.pull.result = restore.PullResult{Verdict: restore.WentBack}

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.scan.inputs) != 0 {
			t.Errorf("scan calls = %d, want 0", len(f.scan.inputs))
		}
		if _, ok := f.health.reported[healthkey.Create(keyWentBack, "vault-1")]; !ok {
			t.Errorf("missing went-back health warning")
		}
	})
}

func TestPassRunSettlesPushErrors(t *testing.T) {
	t.Run("quota exceeded raises storage full warning and returns nil", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		previous := healthkey.Create(keyUploadReservationsFull, "vault-1")
		f.health.reported[previous] = health.Item{Key: previous}
		f.commit.err = transfer.QuotaExceededError{Used: 100, Limit: 50}

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if _, ok := f.health.reported[healthkey.Create(keyStorageFull, "vault-1")]; !ok {
			t.Errorf("missing storage-full health warning")
		}
		if _, present := f.health.reported[previous]; present {
			t.Error("the previous unfinished uploads warning is still active")
		}
		if len(f.progress.statuses) != 0 {
			t.Errorf("status writes = %d, want 0", len(f.progress.statuses))
		}
	})

	t.Run("unfinished uploads raise a retry warning", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		previous := healthkey.Create(keyStorageFull, "vault-1")
		f.health.reported[previous] = health.Item{Key: previous}
		f.commit.err = transfer.ErrUploadReservationsFull
		if err := f.p.run(t.Context()); err != nil {
			t.Fatal(err)
		}
		item := f.health.reported[healthkey.Create(keyUploadReservationsFull, "vault-1")]
		if item.Text != "Too many uploads are unfinished. Try again later." {
			t.Errorf("warning = %q", item.Text)
		}
		if _, present := f.health.reported[previous]; present {
			t.Error("the previous storage-full warning is still active")
		}
	})

	t.Run("write not allowed raises subscription warning and returns nil", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.err = transfer.ErrWriteNotAllowed

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if _, ok := f.health.reported[subscriptiondomain.WarningKey]; !ok {
			t.Errorf("missing subscription warning")
		}
	})

	t.Run("restricted account raises the refusal warning and returns the refusal", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.err = transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil}

		if err := f.p.run(t.Context()); err == nil {
			t.Fatal("run() err = nil, want the refusal")
		}
		item, ok := f.health.reported["writes-refused"]
		if !ok || !strings.HasPrefix(item.Text, "Your changes cannot be sent: ") || !strings.Contains(item.Detail, "abuse_review") {
			t.Errorf("warning = %+v (present %v), want the refusal text and the reason code in the detail", item, ok)
		}
		if _, ok := f.health.reported[subscriptiondomain.WarningKey]; ok {
			t.Error("the subscription warning is raised, want only the refusal")
		}
	})

	t.Run("blob not ready returns nil without warning", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.err = transfer.BlobNotReadyError{Index: 0}

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.health.reported) != 0 {
			t.Errorf("reported health items = %d, want 0", len(f.health.reported))
		}
	})

	t.Run("unsettled push error is returned", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("network down")
		f.scan.err = wantErr

		err := f.p.run(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
	})
}

func TestPassRunSecondPullAndFinish(t *testing.T) {
	t.Run("no work skips second pull and writes status", func(t *testing.T) {
		f := newPassFixture(t)
		f.pull.result = restore.PullResult{
			Verdict:    restore.Same,
			Conflicts:  []string{"c1.md"},
			Resolved:   []string{"r1.md", "r2.md"},
			Unverified: 3,
		}

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.calls) != 1 {
			t.Fatalf("pull calls = %d, want 1", len(f.pull.calls))
		}
		if len(f.progress.statuses) != 1 {
			t.Fatalf("status writes = %d, want 1", len(f.progress.statuses))
		}
		got := f.progress.statuses[0]
		if !got.LastSyncedAt.Equal(f.clock.now) {
			t.Errorf("LastSyncedAt = %v, want %v", got.LastSyncedAt, f.clock.now)
		}
		if got.ConflictCount != 3 {
			t.Errorf("ConflictCount = %d, want 3 (1 conflict + 2 resolved)", got.ConflictCount)
		}
		if _, ok := f.health.reported[healthkey.Create(keyConflicts, "vault-1")]; !ok {
			t.Errorf("missing conflicts health item")
		}
		if _, ok := f.health.reported[healthkey.Create(keyUnverified, "vault-1")]; !ok {
			t.Errorf("missing unverified health item")
		}
	})

	t.Run("sent work triggers second pull and accumulates resolved count", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.outcomes = []ports.CommitOutcome{{
			Path:   "a.md",
			Status: transfer.Committed,
			Record: transfer.FileRecord{FileID: []byte{1}, Path: "a.md", BaseHash: note.Hash([]byte("hi"))},
		}}
		f.pull.fn = func(call int, _ ports.PullInput) (restore.PullResult, error) {
			if call == 1 {
				return restore.PullResult{Verdict: restore.Same, Resolved: []string{"r1.md"}}, nil
			}
			return restore.PullResult{Verdict: restore.Same, Conflicts: []string{"c2.md"}, Resolved: []string{"r2.md"}}, nil
		}

		if err := f.p.run(t.Context()); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.calls) != 2 {
			t.Fatalf("pull calls = %d, want 2", len(f.pull.calls))
		}
		if f.progress.statuses[0].ConflictCount != 3 {
			t.Errorf("ConflictCount = %d, want 3 (1 conflict + 2 accumulated resolved)", f.progress.statuses[0].ConflictCount)
		}
	})

	t.Run("second pull error stops before finish", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.outcomes = []ports.CommitOutcome{{Path: "a.md", Status: transfer.Committed}}
		wantErr := errors.New("second pull failed")
		f.pull.fn = func(call int, _ ports.PullInput) (restore.PullResult, error) {
			if call == 2 {
				return restore.PullResult{}, wantErr
			}
			return restore.PullResult{Verdict: restore.Same}, nil
		}

		err := f.p.run(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.progress.statuses) != 0 {
			t.Errorf("status writes = %d, want 0", len(f.progress.statuses))
		}
	})

	t.Run("finish propagates health and status errors", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("health failed")
		f.health.clearErr = wantErr
		if err := f.p.finish(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("finish() err = %v, want %v", err, wantErr)
		}
		if len(f.progress.statuses) != 0 {
			t.Errorf("status written despite health error")
		}

		f2 := newPassFixture(t)
		statusErr := errors.New("status write failed")
		f2.progress.writeErr = statusErr
		if err := f2.p.finish(t.Context()); !errors.Is(err, statusErr) {
			t.Fatalf("finish() err = %v, want %v", err, statusErr)
		}
	})
}

func TestPassPushGuardAndRestoreAndErrors(t *testing.T) {
	t.Run("read records error", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("read records failed")
		f.state.readRecsErr = wantErr
		if _, err := f.p.push(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("detect error", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("detect failed")
		f.detect.err = wantErr
		if _, err := f.p.push(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("openVault error", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("read link failed")
		f.state.readLinkErr = wantErr
		if _, err := f.p.push(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("guard error", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("guard failed")
		f.guard.err = wantErr
		if _, err := f.p.push(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("guard pause returns false nil without sending", func(t *testing.T) {
		f := newPassFixture(t)
		f.detect.scan.Removals = []transfer.FileRecord{{FileID: []byte{1}, Path: "gone.md", BaseHash: "h1"}}
		f.guard.verdict = transfer.Pause

		isRetry, err := f.p.push(t.Context())
		if err != nil || isRetry {
			t.Fatalf("push() = (%v, %v), want (false, nil)", isRetry, err)
		}
		if len(f.remove.inputs) != 0 || len(f.state.written) != 0 {
			t.Errorf("remove calls = %d, state writes = %d, want 0", len(f.remove.inputs), len(f.state.written))
		}
		if len(f.guard.inputs) != 1 || f.guard.inputs[0].Direction != transfer.DirectionSend {
			t.Errorf("guard inputs = %+v", f.guard.inputs)
		}
	})

	t.Run("guard keep drops removed records and rewinds server seq", func(t *testing.T) {
		f := newPassFixture(t)
		rec1 := transfer.FileRecord{FileID: []byte{1}, Path: "gone.md", BaseHash: "h1"}
		rec2 := transfer.FileRecord{FileID: []byte{2}, Path: "stay.md", BaseHash: "h2"}
		f.state.records = []transfer.FileRecord{rec1, rec2}
		f.detect.scan.Removals = []transfer.FileRecord{rec1}
		f.guard.verdict = transfer.Keep

		isRetry, err := f.p.push(t.Context())
		if err != nil || !isRetry {
			t.Fatalf("push() = (%v, %v), want (true, nil)", isRetry, err)
		}
		if len(f.state.records) != 1 || !bytes.Equal(f.state.records[0].FileID, []byte{2}) {
			t.Errorf("kept records = %+v, want only rec2", f.state.records)
		}
		if f.state.link.ServerSeq != 0 {
			t.Errorf("ServerSeq = %d, want 0", f.state.link.ServerSeq)
		}
		if f.guard.inputs[0].Tracked != 2 {
			t.Errorf("guard Tracked = %d, want 2", f.guard.inputs[0].Tracked)
		}
	})

	t.Run("restore propagates WriteRecords and UpdateLink errors", func(t *testing.T) {
		f := newPassFixture(t)
		writeErr := errors.New("write records failed")
		f.state.writeRecsErr = writeErr
		if err := f.p.restore(t.Context(), nil, nil); !errors.Is(err, writeErr) {
			t.Fatalf("restore() err = %v, want %v", err, writeErr)
		}
		if f.state.updateCalls != 0 {
			t.Errorf("UpdateLink called despite WriteRecords error")
		}

		f2 := newPassFixture(t)
		updErr := errors.New("update link failed")
		f2.state.updateErr = updErr
		if err := f2.p.restore(t.Context(), nil, nil); !errors.Is(err, updErr) {
			t.Fatalf("restore() err = %v, want %v", err, updErr)
		}
	})

	t.Run("step error joins with WriteRecords error", func(t *testing.T) {
		f := newPassFixture(t)
		f.detect.scan.Moves = []transfer.Move{{Record: transfer.FileRecord{FileID: []byte{1}, Path: "old.md"}, To: "new.md"}}
		moveErr := errors.New("move failed")
		writeErr := errors.New("write failed")
		f.move.err = moveErr
		f.state.writeRecsErr = writeErr

		isRetry, err := f.p.push(t.Context())
		if isRetry {
			t.Errorf("isRetry = true, want false")
		}
		if !errors.Is(err, moveErr) || !errors.Is(err, writeErr) {
			t.Fatalf("push() err = %v, want both %v and %v", err, moveErr, writeErr)
		}
	})
}

func TestPassHelpersHasWorkWithoutMovedGetBasesSetRecord(t *testing.T) {
	if hasWork(nil, nil, nil) {
		t.Errorf("hasWork(empty) = true, want false")
	}
	if !hasWork([]transfer.Change{{Path: "a.md"}}, nil, nil) {
		t.Errorf("hasWork(changes) = false, want true")
	}
	if !hasWork(nil, []transfer.Move{{To: "b.md"}}, nil) {
		t.Errorf("hasWork(moves) = false, want true")
	}
	if !hasWork(nil, nil, []transfer.FileRecord{{Path: "c.md"}}) {
		t.Errorf("hasWork(removals) = false, want true")
	}

	changes := []transfer.Change{{Path: "keep.md"}, {Path: "moved.md"}}
	moves := []transfer.Move{{To: "moved.md"}}
	filtered := withoutMoved(changes, moves)
	if len(filtered) != 1 || filtered[0].Path != "keep.md" {
		t.Errorf("withoutMoved = %+v, want [keep.md]", filtered)
	}
	if len(changes) != 2 {
		t.Errorf("withoutMoved mutated original slice")
	}

	bases := getBases([]transfer.FileRecord{
		{Path: "a.md", BaseHash: "ha"},
		{Path: "b.md", BaseHash: "hb"},
	})
	if bases["a.md"] != "ha" || bases["b.md"] != "hb" || len(bases) != 2 {
		t.Errorf("getBases = %+v", bases)
	}

	recs := setRecord(nil, transfer.FileRecord{FileID: []byte{1}, Path: "a.md"})
	recs = setRecord(recs, transfer.FileRecord{FileID: []byte{1}, Path: "a2.md"})
	recs = setRecord(recs, transfer.FileRecord{FileID: []byte{2}, Path: "b.md"})
	if len(recs) != 2 || recs[0].Path != "a2.md" || recs[1].Path != "b.md" {
		t.Errorf("setRecord result = %+v", recs)
	}
}

func TestPassSendMovesAndSendRemovals(t *testing.T) {
	t.Run("sendMoves empty skips committer", func(t *testing.T) {
		f := newPassFixture(t)
		recs, isRetry, err := f.p.sendMoves(t.Context(), transfer.Vault{}, nil, nil)
		if err != nil || isRetry || len(recs) != 0 || len(f.move.inputs) != 0 {
			t.Fatalf("sendMoves(empty) = (%v, %v, %v), calls=%d", recs, isRetry, err, len(f.move.inputs))
		}
	})

	t.Run("sendMoves applies committed and flags mismatch", func(t *testing.T) {
		f := newPassFixture(t)
		f.p.shares = []share.Root{{ID: []byte{9}, Folder: "shared"}}
		oldRec := transfer.FileRecord{FileID: []byte{1}, Path: "old.md"}
		newRec := transfer.FileRecord{FileID: []byte{1}, Path: "new.md", Version: 2}
		f.move.outcomes = []ports.CommitOutcome{
			{Status: transfer.Committed, Record: newRec},
			{Status: transfer.PathTaken, Path: "clash.md"},
		}
		moves := []transfer.Move{{Record: oldRec, To: "new.md"}}

		recs, isRetry, err := f.p.sendMoves(t.Context(), transfer.Vault{ID: []byte{7}}, []transfer.FileRecord{oldRec}, moves)
		if err != nil || !isRetry {
			t.Fatalf("sendMoves() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(recs) != 1 || recs[0].Path != "new.md" {
			t.Errorf("records = %+v, want new.md", recs)
		}
		if len(f.move.inputs) != 1 || len(f.move.inputs[0].Shares) != 1 {
			t.Errorf("move input shares not forwarded: %+v", f.move.inputs)
		}
	})

	t.Run("sendRemovals empty skips committer", func(t *testing.T) {
		f := newPassFixture(t)
		recs, isRetry, err := f.p.sendRemovals(t.Context(), transfer.Vault{}, nil, nil)
		if err != nil || isRetry || len(recs) != 0 || len(f.remove.inputs) != 0 {
			t.Fatalf("sendRemovals(empty) = (%v, %v, %v), calls=%d", recs, isRetry, err, len(f.remove.inputs))
		}
	})

	t.Run("sendRemovals error returns error", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("remove failed")
		f.remove.err = wantErr
		_, isRetry, err := f.p.sendRemovals(t.Context(), transfer.Vault{}, nil, []transfer.FileRecord{{FileID: []byte{1}}})
		if isRetry || !errors.Is(err, wantErr) {
			t.Fatalf("sendRemovals() = (%v, %v), want (false, %v)", isRetry, err, wantErr)
		}
	})

	t.Run("sendRemovals handles committed, already removed, parent mismatch, and path taken", func(t *testing.T) {
		f := newPassFixture(t)
		r1 := transfer.FileRecord{FileID: []byte{1}, Path: "del1.md", Version: 3}
		r2 := transfer.FileRecord{FileID: []byte{2}, Path: "del2.md", Version: 1}
		r3 := transfer.FileRecord{FileID: []byte{3}, Path: "retry1.md", Version: 2}
		r4 := transfer.FileRecord{FileID: []byte{4}, Path: "retry2.md", Version: 2}
		r5 := transfer.FileRecord{FileID: []byte{5}, Path: "other.md", Version: 2}

		f.remove.outcomes = []ports.CommitOutcome{
			{Status: transfer.Committed, FileID: []byte{1}, Path: "del1.md", RevID: []byte{0xaa}, Record: r1},
			{
				Status: transfer.ParentMismatch,
				FileID: []byte{2},
				Head:   &note.StoredRevision{ID: []byte{0xbb}, Revision: &note.Revision{IsDeleted: true}},
			},
			{
				Status: transfer.ParentMismatch,
				FileID: []byte{3},
				Head:   &note.StoredRevision{ID: []byte{0xcc}, Revision: &note.Revision{IsDeleted: false}},
			},
			{Status: transfer.PathTaken, FileID: []byte{4}},
			{Status: transfer.TooLarge, FileID: []byte{5}},
		}

		recs, isRetry, err := f.p.sendRemovals(t.Context(), transfer.Vault{}, []transfer.FileRecord{r1, r2, r3, r4, r5}, []transfer.FileRecord{r1, r2, r3, r4, r5})
		if err != nil || !isRetry {
			t.Fatalf("sendRemovals() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(recs) != 3 {
			t.Fatalf("remaining records = %d, want 3 (r3, r4, r5)", len(recs))
		}
		if len(f.state.link.Removed) != 1 {
			t.Fatalf("link.Removed = %+v, want 1 entry for r1", f.state.link.Removed)
		}
		got := f.state.link.Removed[0]
		if !bytes.Equal(got.FileID, []byte{1}) || got.Path != "del1.md" || got.Version != 4 || got.RemovedAt != f.clock.now.Unix() {
			t.Errorf("RemovedFile = %+v", got)
		}
	})

	t.Run("sendRemovals without committed skips UpdateLink", func(t *testing.T) {
		f := newPassFixture(t)
		r1 := transfer.FileRecord{FileID: []byte{1}, Path: "a.md"}
		f.remove.outcomes = []ports.CommitOutcome{{
			Status: transfer.ParentMismatch,
			FileID: []byte{1},
			Head:   &note.StoredRevision{Revision: &note.Revision{IsDeleted: true}},
		}}
		recs, isRetry, err := f.p.sendRemovals(t.Context(), transfer.Vault{}, []transfer.FileRecord{r1}, []transfer.FileRecord{r1})
		if err != nil || isRetry || len(recs) != 0 {
			t.Fatalf("sendRemovals() = (%v, %v, %v)", recs, isRetry, err)
		}
		if f.state.updateCalls != 0 {
			t.Errorf("UpdateLink calls = %d, want 0", f.state.updateCalls)
		}
	})
}

func TestTakeBatchBoundaries(t *testing.T) {
	t.Run("empty returns nil", func(t *testing.T) {
		batch, rest := takeBatch(nil)
		if len(batch) != 0 || rest != nil {
			t.Fatalf("takeBatch(nil) = (%d, %v)", len(batch), rest)
		}
	})

	t.Run("splits at maxBatchFiles boundary", func(t *testing.T) {
		exact := make([]transfer.Change, maxBatchFiles)
		for i := range exact {
			exact[i] = transfer.Change{Path: fmt.Sprintf("f%d.md", i), Size: 10}
		}
		batch, rest := takeBatch(exact)
		if len(batch) != maxBatchFiles || rest != nil {
			t.Fatalf("takeBatch(200) = (%d, %d), want (200, 0)", len(batch), len(rest))
		}

		over := append(slices.Clone(exact), transfer.Change{Path: "extra.md", Size: 10})
		batch, rest = takeBatch(over)
		if len(batch) != maxBatchFiles || len(rest) != 1 || rest[0].Path != "extra.md" {
			t.Fatalf("takeBatch(201) = (%d, %d), want (200, 1)", len(batch), len(rest))
		}
	})

	t.Run("splits at maxBatchBytes only for small files up to SmallFileLimit", func(t *testing.T) {
		// 4 files of exactly SmallFileLimit (4 MiB) == maxBatchBytes (16 MiB) fit in one batch.
		four := make([]transfer.Change, 4)
		for i := range four {
			four[i] = transfer.Change{Path: fmt.Sprintf("s%d.md", i), Size: note.SmallFileLimit}
		}
		batch, rest := takeBatch(four)
		if len(batch) != 4 || rest != nil {
			t.Fatalf("takeBatch(4*4MiB) = (%d, %d), want (4, 0)", len(batch), len(rest))
		}

		// 5th file of SmallFileLimit pushes total to 20 MiB > 16 MiB and splits at 4.
		five := append(slices.Clone(four), transfer.Change{Path: "s5.md", Size: note.SmallFileLimit})
		batch, rest = takeBatch(five)
		if len(batch) != 4 || len(rest) != 1 {
			t.Fatalf("takeBatch(5*4MiB) = (%d, %d), want (4, 1)", len(batch), len(rest))
		}

		// Files above SmallFileLimit do not count toward maxBatchBytes.
		big := make([]transfer.Change, 5)
		for i := range big {
			big[i] = transfer.Change{Path: fmt.Sprintf("b%d.bin", i), Size: note.SmallFileLimit + 1}
		}
		batch, rest = takeBatch(big)
		if len(batch) != 5 || rest != nil {
			t.Fatalf("takeBatch(5 big files) = (%d, %d), want (5, 0)", len(batch), len(rest))
		}
	})
}

func TestPassSendFilesAndSendBatchAndEditsOverRemovals(t *testing.T) {
	t.Run("sendFiles processes multiple batches and propagates WriteRecords error", func(t *testing.T) {
		f := newPassFixture(t)
		changes := make([]transfer.Change, maxBatchFiles+1)
		for i := range changes {
			p := fmt.Sprintf("n%d.md", i)
			changes[i] = transfer.Change{Path: p, Size: 1}
			f.addSmallFile(p, []byte("x"))
		}
		f.commit.fn = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			out := make([]ports.CommitOutcome, len(in.Files))
			for i, fl := range in.Files {
				status := transfer.Committed
				if call == 1 && i == 0 {
					status = transfer.PathTaken
				}
				out[i] = ports.CommitOutcome{Path: fl.Path, Status: status, Record: transfer.FileRecord{FileID: []byte(fl.Path), Path: fl.Path}}
			}
			return out, nil
		}

		recs, isRetry, err := f.p.sendFiles(t.Context(), transfer.Vault{}, nil, changes)
		if err != nil || !isRetry {
			t.Fatalf("sendFiles() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(f.commit.inputs) != 2 || len(f.state.written) != 2 {
			t.Errorf("commit calls = %d, state writes = %d, want 2 each", len(f.commit.inputs), len(f.state.written))
		}
		if len(recs) != maxBatchFiles {
			t.Errorf("committed records = %d, want %d", len(recs), maxBatchFiles)
		}

		f2 := newPassFixture(t)
		f2.addSmallFile("a.md", []byte("x"))
		f2.commit.outcomes = []ports.CommitOutcome{{Path: "a.md", Status: transfer.Committed}}
		writeErr := errors.New("disk full")
		f2.state.writeRecsErr = writeErr
		if _, _, err := f2.p.sendFiles(t.Context(), transfer.Vault{}, nil, []transfer.Change{{Path: "a.md", Size: 1}}); !errors.Is(err, writeErr) {
			t.Fatalf("sendFiles() err = %v, want %v", err, writeErr)
		}
	})

	t.Run("sendBatch skips commit when all files are conflicted or missing", func(t *testing.T) {
		f := newPassFixture(t)
		f.p.conflicts = []string{"conflicted.md"}
		changes := []transfer.Change{
			{Path: "conflicted.md", Size: 2},
			{Path: "missing.md", Size: 2},
		}
		recs, isRetry, err := f.p.sendBatch(t.Context(), transfer.Vault{}, nil, changes)
		if err != nil || isRetry || len(recs) != 0 || len(f.commit.inputs) != 0 {
			t.Fatalf("sendBatch() = (%v, %v, %v), commit calls = %d", recs, isRetry, err, len(f.commit.inputs))
		}
	})

	t.Run("sendBatch retries pruned file as new file and deleted head with new parent", func(t *testing.T) {
		f := newPassFixture(t)
		prunedID := []byte{1, 1}
		deletedID := []byte{2, 2}
		newID := []byte{9, 9}
		records := []transfer.FileRecord{
			{FileID: prunedID, Path: "pruned.md", HeadRev: []byte{10}, Version: 3},
			{FileID: deletedID, Path: "deleted.md", HeadRev: []byte{20}, Version: 4},
		}
		f.addSmallFile("pruned.md", []byte("p"))
		f.addSmallFile("deleted.md", []byte("d"))
		f.addSmallFile("clash.md", []byte("c"))
		f.addSmallFile("stale.md", []byte("s"))

		f.commit.fn = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{
					{Path: "pruned.md", Status: transfer.ParentMismatch, Head: nil},
					{Path: "deleted.md", Status: transfer.ParentMismatch, Head: &note.StoredRevision{
						ID:       []byte{21},
						Revision: &note.Revision{IsDeleted: true, FileVersion: 5},
					}},
					{Path: "clash.md", Status: transfer.CaseClash},
					{Path: "stale.md", Status: transfer.StaleEpoch},
				}, nil
			}
			if len(in.Files) != 2 {
				t.Errorf("retry files = %d, want 2", len(in.Files))
			}
			if in.Files[0].FileID != nil || in.Files[0].ParentRev != nil || in.Files[0].ParentVersion != 0 {
				t.Errorf("pruned retry file not reset: %+v", in.Files[0])
			}
			if !bytes.Equal(in.Files[1].FileID, deletedID) || !bytes.Equal(in.Files[1].ParentRev, []byte{21}) || in.Files[1].ParentVersion != 5 {
				t.Errorf("deleted retry file parent wrong: %+v", in.Files[1])
			}
			return []ports.CommitOutcome{
				{Path: "pruned.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: newID, Path: "pruned.md", Version: 1}},
				{Path: "deleted.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: deletedID, Path: "deleted.md", Version: 6}},
			}, nil
		}

		changes := []transfer.Change{
			{Path: "pruned.md", Size: 1},
			{Path: "deleted.md", Size: 1},
			{Path: "clash.md", Size: 1},
			{Path: "stale.md", Size: 1},
		}
		got, isRetry, err := f.p.sendBatch(t.Context(), transfer.Vault{}, records, changes)
		if err != nil || isRetry {
			t.Fatalf("sendBatch() = (isRetry=%v, err=%v), want (false, nil)", isRetry, err)
		}
		if len(got) != 2 {
			t.Fatalf("records = %+v, want 2 (old prunedID removed, newID and deletedID present)", got)
		}
		if slices.ContainsFunc(got, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, prunedID) }) {
			t.Errorf("old pruned FileID was not deleted")
		}
		if !f.p.isStaleEpoch {
			t.Errorf("isStaleEpoch = false, want true")
		}
		if !slices.Equal(f.p.clashes, []string{"clash.md"}) {
			t.Errorf("clashes = %v, want [clash.md]", f.p.clashes)
		}
		// Deduplicating clashes: recording same path again does not duplicate.
		f.p.recordClashes([]ports.CommitOutcome{{Path: "clash.md", Status: transfer.CaseClash}})
		if len(f.p.clashes) != 1 {
			t.Errorf("clashes duplicated: %v", f.p.clashes)
		}
	})

	t.Run("sendBatch propagates second commit error", func(t *testing.T) {
		f := newPassFixture(t)
		f.addSmallFile("a.md", []byte("a"))
		wantErr := errors.New("second commit failed")
		f.commit.fn = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{{Path: "a.md", Status: transfer.ParentMismatch, Head: nil}}, nil
			}
			return nil, wantErr
		}
		records := []transfer.FileRecord{{FileID: []byte{1}, Path: "a.md", HeadRev: []byte{2}, Version: 1}}
		if _, _, err := f.p.sendBatch(t.Context(), transfer.Vault{}, records, []transfer.Change{{Path: "a.md", Size: 1}}); !errors.Is(err, wantErr) {
			t.Fatalf("sendBatch() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("getEditsOverRemovals ignores non-deleted head and empty parent", func(t *testing.T) {
		files := []transfer.File{
			{FileID: []byte{1}, ParentRev: nil},
			{FileID: []byte{2}, ParentRev: []byte{9}},
			{FileID: []byte{3}, ParentRev: []byte{9}},
		}
		outcomes := []ports.CommitOutcome{
			{Status: transfer.ParentMismatch, Head: nil},
			{Status: transfer.ParentMismatch, Head: &note.StoredRevision{ID: []byte{8}, Revision: &note.Revision{IsDeleted: false}}},
			{Status: transfer.Committed},
		}
		if got := getEditsOverRemovals(files, outcomes); len(got) != 0 {
			t.Errorf("getEditsOverRemovals = %+v, want empty", got)
		}
	})
}

func TestPassOpenVaultAndReadBody(t *testing.T) {
	t.Run("openVault decodes epoch 0 and later keys", func(t *testing.T) {
		f := newPassFixture(t)
		key1 := bytes.Repeat([]byte{0x22}, 32)
		f.state.link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: key1}}

		vault, err := f.p.openVault(t.Context())
		if err != nil {
			t.Fatalf("openVault() err = %v", err)
		}
		if len(vault.Later) != 1 || vault.Later[0].Epoch != 1 || vault.Later[0].Key != [32]byte(key1) {
			t.Errorf("vault.Later = %+v", vault.Later)
		}
	})

	t.Run("openVault returns errors on bad hex and crypto failure", func(t *testing.T) {
		f := newPassFixture(t)
		f.state.link.RemoteVaultID = "not-hex!"
		if _, err := f.p.openVault(t.Context()); err == nil {
			t.Fatalf("openVault(bad hex) err = nil, want error")
		}

		f2 := newPassFixture(t)
		wantErr := errors.New("decrypt failed")
		f2.crypto.openErr = wantErr
		if _, err := f2.p.openVault(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("openVault(crypto err) = %v, want %v", err, wantErr)
		}
	})

	t.Run("readBody handles large file, small file, grown file, partial read, missing, and error", func(t *testing.T) {
		f := newPassFixture(t)
		f.files.stats["big.bin"] = domain.FileStat{Path: "big.bin", Size: note.SmallFileLimit + 100}
		f.files.statErr["big-err.bin"] = errors.New("io error")

		f.transfers.ranges["small.md"] = host.ByteRange{
			Content: []byte("abc"),
			Stat:    domain.FileStat{Path: "small.md", Size: 3},
		}
		f.transfers.ranges["grew.md"] = host.ByteRange{
			Content: []byte("abc"),
			Stat:    domain.FileStat{Path: "grew.md", Size: note.SmallFileLimit + 5},
		}
		f.transfers.ranges["partial.md"] = host.ByteRange{
			Content: []byte("ab"),
			Stat:    domain.FileStat{Path: "partial.md", Size: 5},
		}
		f.transfers.readErr["small-err.md"] = errors.New("read failed")

		bigFile := transfer.File{Path: "big.bin"}
		ok, err := f.p.readBody(t.Context(), &bigFile, note.SmallFileLimit+1)
		if err != nil || !ok || bigFile.Stat == nil || bigFile.Stat.Size != note.SmallFileLimit+100 {
			t.Fatalf("readBody(big) = (%v, %v, %+v)", ok, err, bigFile.Stat)
		}

		missingBig := transfer.File{Path: "missing-big.bin"}
		if ok, err := f.p.readBody(t.Context(), &missingBig, note.SmallFileLimit+1); err != nil || ok {
			t.Fatalf("readBody(missing big) = (%v, %v), want (false, nil)", ok, err)
		}

		errBig := transfer.File{Path: "big-err.bin"}
		if _, err := f.p.readBody(t.Context(), &errBig, note.SmallFileLimit+1); err == nil {
			t.Fatalf("readBody(big err) = nil, want error")
		}

		smallFile := transfer.File{Path: "small.md"}
		ok, err = f.p.readBody(t.Context(), &smallFile, note.SmallFileLimit)
		if err != nil || !ok || string(smallFile.Content) != "abc" {
			t.Fatalf("readBody(small) = (%v, %v, %q)", ok, err, smallFile.Content)
		}

		grewFile := transfer.File{Path: "grew.md"}
		ok, err = f.p.readBody(t.Context(), &grewFile, 10)
		if err != nil || !ok || grewFile.Stat == nil || grewFile.Content != nil {
			t.Fatalf("readBody(grew) = (%v, %v, stat=%v)", ok, err, grewFile.Stat)
		}

		partialFile := transfer.File{Path: "partial.md"}
		ok, err = f.p.readBody(t.Context(), &partialFile, 10)
		if err != nil || ok {
			t.Fatalf("readBody(partial) = (%v, %v), want (false, nil)", ok, err)
		}

		missingSmall := transfer.File{Path: "missing-small.md"}
		if ok, err := f.p.readBody(t.Context(), &missingSmall, 10); err != nil || ok {
			t.Fatalf("readBody(missing small) = (%v, %v), want (false, nil)", ok, err)
		}

		errSmall := transfer.File{Path: "small-err.md"}
		if _, err := f.p.readBody(t.Context(), &errSmall, 10); err == nil {
			t.Fatalf("readBody(small err) = nil, want error")
		}
	})
}

func TestPassPushAgainAndWrapKeysForShares(t *testing.T) {
	t.Run("pushAgain refreshes shares and retries push on StaleEpoch", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "s/a.md", Size: 1}}
		f.addSmallFile("s/a.md", []byte("a"))
		f.shares.shares = []share.Root{{ID: []byte{5}, Folder: "s", Epoch: 2}}
		f.commit.fn = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.StaleEpoch}}, nil
			}
			if len(in.Shares) != 1 || in.Shares[0].Epoch != 2 {
				t.Errorf("second push shares = %+v, want epoch 2", in.Shares)
			}
			return []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.PathTaken}}, nil
		}

		isRetry, err := f.p.pushAgain(t.Context())
		if err != nil || !isRetry {
			t.Fatalf("pushAgain() = (%v, %v), want (true, nil)", isRetry, err)
		}
		if f.shares.calls != 1 || !f.p.isSent || f.p.isStaleEpoch {
			t.Errorf("shares.calls=%d isSent=%v isStaleEpoch=%v", f.shares.calls, f.p.isSent, f.p.isStaleEpoch)
		}
	})

	t.Run("pushAgain returns Shares error on StaleEpoch", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.changes = []transfer.Change{{Path: "s/a.md", Size: 1}}
		f.addSmallFile("s/a.md", []byte("a"))
		f.commit.outcomes = []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.StaleEpoch}}
		wantErr := errors.New("shares fetch failed")
		f.shares.err = wantErr

		isRetry, err := f.p.pushAgain(t.Context())
		if isRetry || !errors.Is(err, wantErr) {
			t.Fatalf("pushAgain() = (%v, %v), want (false, %v)", isRetry, err, wantErr)
		}
	})

	t.Run("wrapKeysForShares rewraps only open shares in PhaseCreated", func(t *testing.T) {
		f := newPassFixture(t)
		f.p.shares = []share.Root{
			{ID: []byte{1}, Folder: "closed", IsClosed: true, Phase: share.PhaseCreated},
			{ID: []byte{2}, Folder: "active", IsClosed: false, Phase: share.PhaseActive},
			{ID: []byte{3}, Folder: "creating", IsClosed: false, Phase: share.PhaseCreated},
		}
		if err := f.p.wrapKeysForShares(t.Context()); err != nil {
			t.Fatalf("wrapKeysForShares() err = %v", err)
		}
		if len(f.rewrap.roots) != 1 || f.rewrap.roots[0].Folder != "creating" {
			t.Errorf("rewrapped roots = %+v, want only creating", f.rewrap.roots)
		}

		wantErr := errors.New("rewrap failed")
		f.rewrap.err = wantErr
		if err := f.p.wrapKeysForShares(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("wrapKeysForShares() err = %v, want %v", err, wantErr)
		}
	})
}
