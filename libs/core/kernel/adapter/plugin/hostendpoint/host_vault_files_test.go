package hostendpoint_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/hold"
)

// diskVaults is the vaults of an installation over folders on disk: the real readers and writers
// under the use cases of the host, and the index, the moves and the window as stand-ins the test
// controls.
type diskVaults struct {
	mu      sync.Mutex
	current *domain.Vault
	vaults  map[domain.VaultID]domain.Vault
	state   plugin.IndexState
	scanned [][]string
	// waiting counts the holds of a vault asked for that have not been answered.
	waiting int

	moves chan struct{}
}

func (d *diskVaults) setCurrent(v *domain.Vault) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.current = v
}

func (d *diskVaults) setState(state plugin.IndexState) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state = state
}

func (d *diskVaults) getScannedBatches() [][]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.scanned)
}

func (d *diskVaults) addWaiting(delta int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.waiting += delta
}

func (d *diskVaults) countWaiting() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.waiting
}

// countedLocks are the locks of the vaults, counting the callers that wait for one.
type countedLocks struct {
	vaultport.VaultLocks
	disk *diskVaults
}

func (c countedLocks) Lock(ctx context.Context, v domain.Vault) (func(), error) {
	c.disk.addWaiting(1)
	defer c.disk.addWaiting(-1)
	return c.VaultLocks.Lock(ctx, v)
}

func (d *diskVaults) access(t *testing.T) *vaultapi.Access {
	t.Helper()
	readers := vaultreader.Readers{}
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	index := func(_ context.Context, _ domain.Vault, paths []string) error {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.scanned = append(d.scanned, slices.Clone(paths))
		return nil
	}
	return hostvault.NewAccess(
		hostvault.Session{
			GetCurrent: func() (domain.Vault, bool) {
				d.mu.Lock()
				defer d.mu.Unlock()
				if d.current == nil {
					return domain.Vault{}, false
				}
				return *d.current, true
			},
			ListVaults: func() ([]domain.Vault, error) {
				d.mu.Lock()
				defer d.mu.Unlock()
				out := []domain.Vault{}
				for _, one := range d.vaults {
					out = append(out, one)
				}
				slices.SortFunc(out, func(a, b domain.Vault) int { return compareIDs(a.ID, b.ID) })
				return out, nil
			},
			Find: func(id domain.VaultID) (domain.Vault, error) {
				d.mu.Lock()
				defer d.mu.Unlock()
				found, isKnown := d.vaults[id]
				if !isKnown {
					return domain.Vault{}, domain.ErrUnavailable
				}
				return found, nil
			},
			IndexState: func(context.Context, domain.Vault) (plugin.IndexState, error) {
				d.mu.Lock()
				defer d.mu.Unlock()
				return d.state, nil
			},
			WatchMoves: func(context.Context) (<-chan struct{}, error) { return d.moves, nil },
		},
		hostvault.Files{
			Stat:        file.NewHashFile(readers, writers),
			ReadFile:    file.NewReadFile(readers, writers),
			RangeReader: file.Read{Readers: readers},
		},
		hostvault.Writer{
			Write:  file.NewWriteFile(writers, index),
			Create: file.NewCreateFile(writers, index),
			Index:  file.NewScanFiles(index),
			Locks:  hold.NewLocks(countedLocks{VaultLocks: writers, disk: d}, testsupport.NewClock(), testsupport.NewEntropy(), hold.LockHold),
		},
		hostvault.Lookups{},
		hostvault.Arranger{},
		hostvault.Stores{Cache: appstate.NewPluginCaches(t.TempDir())},
	)
}

func compareIDs(a, b domain.VaultID) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func newDiskVaults(t *testing.T, files map[string]string) (*diskVaults, hostendpoint.HostVaultClient) {
	t.Helper()
	physics := vaulttest.NewVault(t, files)
	physics.ID, physics.Name = "v1", "Physics"
	chemistry := vaulttest.NewVault(t, map[string]string{"Baikal.md": "# Baikal\n"})
	chemistry.ID, chemistry.Name = "v2", "Chemistry"
	disk := &diskVaults{
		current: &physics,
		vaults:  map[domain.VaultID]domain.Vault{physics.ID: physics, chemistry.ID: chemistry},
		state:   plugin.IndexState{Status: plugin.Indexed},
		moves:   make(chan struct{}, 4),
	}
	return disk, openReadEndpoint(t, disk.access(t))
}

func TestTheVaultTheWindowShowsIsNamed(t *testing.T) {
	disk, client := newDiskVaults(t, nil)

	res, err := client.GetHostVault(t.Context(), connect.NewRequest(&v1.GetHostVaultRequest{}))
	if err != nil {
		t.Fatal(err)
	}

	if res.Msg.GetId() != "v1" || res.Msg.GetName() != "Physics" || res.Msg.GetPath() == "" {
		t.Errorf("the vault was %v", res.Msg)
	}
	disk.setCurrent(nil)
	res, err = client.GetHostVault(t.Context(), connect.NewRequest(&v1.GetHostVaultRequest{}))
	if err != nil || res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Errorf("a host showing none answered %v (%v)", res.Msg, err)
	}
}

func TestAReadFileReturnsItsContentAndFingerprint(t *testing.T) {
	_, client := newDiskVaults(t, map[string]string{"samples/A.md": "body"})

	res, err := client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: "samples/A.md"}))
	if err != nil {
		t.Fatal(err)
	}

	if string(res.Msg.GetContent()) != "body" || res.Msg.GetStat().GetPath() != "samples/A.md" || res.Msg.GetStat().GetSize() != 4 {
		t.Errorf("the file came back as %v", res.Msg)
	}
	missing, err := client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: "nothing.md"}))
	if err != nil || missing.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("a file that is not there was answered %v (%v)", missing.Msg, err)
	}
}

func TestAFileIsSavedOnlyOverWhatWasRead(t *testing.T) {
	disk, client := newDiskVaults(t, map[string]string{"samples/A.md": "body"})
	read, err := client.StatFile(t.Context(), connect.NewRequest(&v1.StatFileRequest{Path: "samples/A.md"}))
	if err != nil {
		t.Fatal(err)
	}

	first, err := client.WriteFile(t.Context(), connect.NewRequest(&v1.WriteFileRequest{
		Path: "samples/A.md", Content: []byte("new"), Baseline: read.Msg.GetStat(),
	}))
	if err != nil || first.Msg.GetError() != 0 || first.Msg.GetStat().GetSize() != 3 {
		t.Fatalf("the write was answered %v (%v)", first.Msg, err)
	}
	second, err := client.WriteFile(t.Context(), connect.NewRequest(&v1.WriteFileRequest{
		Path: "samples/A.md", Content: []byte("again"), Baseline: read.Msg.GetStat(),
	}))

	if err != nil || second.Msg.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Errorf("a write over what moved was answered %v (%v)", second.Msg, err)
	}
	got, err := client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: "samples/A.md"}))
	if err != nil || string(got.Msg.GetContent()) != "new" {
		t.Errorf("the file holds %q (%v)", got.Msg.GetContent(), err)
	}
	if scanned := disk.getScannedBatches(); len(scanned) != 1 || !slices.Equal(scanned[0], []string{"samples/A.md"}) {
		t.Errorf("the index was scanned for %v, want the one write that was kept", scanned)
	}
}

func TestAFileThatIsNotANoteIsSavedOverWhatWasRead(t *testing.T) {
	_, client := newDiskVaults(t, map[string]string{"lists/todo.txt": "Milk\n"})
	read, err := client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: "lists/todo.txt"}))
	if err != nil {
		t.Fatal(err)
	}

	written, err := client.WriteFile(t.Context(), connect.NewRequest(&v1.WriteFileRequest{
		Path: "lists/todo.txt", Content: []byte("Milk\nBread\n"), Baseline: read.Msg.GetStat(),
	}))

	if err != nil || written.Msg.GetError() != 0 {
		t.Fatalf("a write of a text file was answered %v (%v)", written.Msg, err)
	}
	got, err := client.ReadFile(t.Context(), connect.NewRequest(&v1.ReadFileRequest{Path: "lists/todo.txt"}))
	if err != nil || string(got.Msg.GetContent()) != "Milk\nBread\n" {
		t.Errorf("the file holds %q (%v)", got.Msg.GetContent(), err)
	}
}

func TestAFileOfTheServiceFolderIsNotSaved(t *testing.T) {
	disk, client := newDiskVaults(t, nil)
	disk.mu.Lock()
	root := disk.current.Path
	disk.mu.Unlock()
	if err := os.WriteFile(filepath.Join(root, ".numen", "notes.txt"), []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	written, err := client.WriteFile(t.Context(), connect.NewRequest(&v1.WriteFileRequest{
		Path: ".numen/notes.txt", Content: []byte("replaced\n"),
	}))

	if err == nil && written.Msg.GetError() == 0 {
		t.Errorf("a file of the service folder was written: %v", written.Msg)
	}
	raw, readErr := os.ReadFile(filepath.Join(root, ".numen", "notes.txt"))
	if readErr != nil || string(raw) != "kept\n" {
		t.Errorf("the service file holds %q (%v)", raw, readErr)
	}
}

func TestAFileIsMadeOnlyWhereNoneExists(t *testing.T) {
	_, client := newDiskVaults(t, nil)

	first, err := client.CreateFile(t.Context(), connect.NewRequest(&v1.CreateFileRequest{Path: "samples/B.md", Content: []byte("b")}))
	if err != nil || first.Msg.GetError() != 0 {
		t.Fatalf("the first was answered %v (%v)", first.Msg, err)
	}
	second, err := client.CreateFile(t.Context(), connect.NewRequest(&v1.CreateFileRequest{Path: "samples/B.md", Content: []byte("b")}))

	if err != nil || second.Msg.GetError() != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a file made over one was answered %v (%v)", second.Msg, err)
	}
}

func TestLockVaultRefusesASecondLockUntilUnlockVault(t *testing.T) {
	_, client := newDiskVaults(t, nil)
	locked, err := client.LockVault(t.Context(), connect.NewRequest(&v1.LockVaultRequest{}))
	if err != nil || locked.Msg.GetLock() == "" {
		t.Fatalf("the lock was answered %v (%v)", locked.Msg, err)
	}

	type answer struct {
		res *connect.Response[v1.LockVaultResponse]
		err error
	}
	second := make(chan answer, 1)
	go func() {
		res, err := client.LockVault(t.Context(), connect.NewRequest(&v1.LockVaultRequest{}))
		second <- answer{res: res, err: err}
	}()
	select {
	case <-second:
		t.Fatal("a second lock was granted while the first was held")
	case <-time.After(50 * time.Millisecond):
	}
	for range 2 {
		if _, err := client.UnlockVault(t.Context(), connect.NewRequest(&v1.UnlockVaultRequest{Lock: locked.Msg.GetLock()})); err != nil {
			t.Fatal(err)
		}
	}

	again := <-second
	if again.err != nil || again.res.Msg.GetLock() == "" || again.res.Msg.GetLock() == locked.Msg.GetLock() {
		t.Errorf("the second lock after the release was answered %v (%v)", again.res, again.err)
	}
}

func TestTheIndexIsBroughtLevelWithTheFilesNamed(t *testing.T) {
	disk, client := newDiskVaults(t, map[string]string{"samples/A.md": "body"})

	if _, err := client.ScanFiles(t.Context(), connect.NewRequest(&v1.ScanFilesRequest{Paths: []string{"samples/A.md"}})); err != nil {
		t.Fatal(err)
	}

	if scanned := disk.getScannedBatches(); len(scanned) != 1 || !slices.Equal(scanned[0], []string{"samples/A.md"}) {
		t.Errorf("the index was scanned for %v", scanned)
	}
}

func TestReadCacheAndWriteCacheKeepEntriesPerPluginAndName(t *testing.T) {
	_, client := newDiskVaults(t, nil)
	ctx := t.Context()

	before, err := client.ReadCache(ctx, connect.NewRequest(&v1.ReadCacheRequest{Name: "schedules"}))
	if err != nil || before.Msg.GetIsFound() {
		t.Fatalf("an empty cache answered %v (%v)", before.Msg, err)
	}
	if _, err := client.WriteCache(ctx, connect.NewRequest(&v1.WriteCacheRequest{Name: "schedules", Content: []byte("{}")})); err != nil {
		t.Fatal(err)
	}
	after, err := client.ReadCache(ctx, connect.NewRequest(&v1.ReadCacheRequest{Name: "schedules"}))

	if err != nil || !after.Msg.GetIsFound() || string(after.Msg.GetContent()) != "{}" {
		t.Errorf("the cache answered %v (%v)", after.Msg, err)
	}
}

func TestAHeaderNamesTheVaultACallWorks(t *testing.T) {
	_, client := newDiskVaults(t, nil)
	req := connect.NewRequest(&v1.GetHostVaultRequest{})
	req.Header().Set("Numen-Vault", "v2")

	res, err := client.GetHostVault(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	unknown := connect.NewRequest(&v1.GetHostVaultRequest{})
	unknown.Header().Set("Numen-Vault", "v9")
	_, rejected := client.GetHostVault(t.Context(), unknown)

	if res.Msg.GetName() != "Chemistry" || connect.CodeOf(rejected) != connect.CodeNotFound {
		t.Errorf("the vault was %v, and an unknown one was answered %v", res.Msg, rejected)
	}
}

func TestEveryVaultOfTheInstallationIsListed(t *testing.T) {
	_, client := newDiskVaults(t, nil)

	res, err := client.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil {
		t.Fatal(err)
	}

	got := []string{}
	for _, one := range res.Msg.GetVaults() {
		got = append(got, one.GetId()+" "+one.GetName())
	}
	if !slices.Equal(got, []string{"v1 Physics", "v2 Chemistry"}) {
		t.Errorf("the vaults were %v", got)
	}
}

func TestTheIndexStateOfAVaultIsAnswered(t *testing.T) {
	disk, client := newDiskVaults(t, nil)
	cases := map[plugin.IndexStatus]v1.HostIndexState{
		plugin.Indexed:     v1.HostIndexState_HOST_INDEX_STATE_INDEXED,
		plugin.Indexing:    v1.HostIndexState_HOST_INDEX_STATE_INDEXING,
		plugin.IndexFailed: v1.HostIndexState_HOST_INDEX_STATE_FAILED,
	}
	for status, want := range cases {
		disk.setState(plugin.IndexState{Status: status, Reason: "why"})

		res, err := client.IndexVault(t.Context(), connect.NewRequest(&v1.IndexVaultRequest{}))

		if err != nil || res.Msg.GetState() != want || res.Msg.GetReason() != "why" {
			t.Errorf("status %v was answered %v (%v)", status, res.Msg, err)
		}
	}
}

func TestAWatchOfMovesTellsThatSomethingMoved(t *testing.T) {
	disk, client := newDiskVaults(t, nil)
	stream, err := client.WatchIndexChanges(t.Context(), connect.NewRequest(&v1.WatchIndexChangesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, stream)
	if !stream.Receive() {
		t.Fatalf("the watch began with %v", stream.Err())
	}

	disk.moves <- struct{}{}

	if !stream.Receive() {
		t.Errorf("nothing received of the move: %v", stream.Err())
	}
}
