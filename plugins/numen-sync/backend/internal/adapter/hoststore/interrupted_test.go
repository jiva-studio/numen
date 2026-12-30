package hoststore_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	sdkhost "github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/localchanges"
)

const unlimitedSteps = 1000

var errInterrupted = errors.New("the host stopped")

// interruptedHost is the host of a vault that lists files. Its calls that change the vault fail once steps of them
// have succeeded.
type interruptedHost struct {
	*storetest.Host
	steps  int
	listed []sdkhost.AbsentFile
}

func (h *interruptedHost) countStep() error {
	if h.steps == 0 {
		return errInterrupted
	}
	h.steps--
	return nil
}

func (h *interruptedHost) isListed(path string) bool {
	return slices.ContainsFunc(h.listed, func(one sdkhost.AbsentFile) bool { return one.Path == path })
}

func (h *interruptedHost) Store(id domain.VaultID) ports.Store {
	return interruptedStore{Store: h.Host.Store(id), host: h}
}

func (h *interruptedHost) GetAbsent(domain.VaultID) ports.Absent { return interruptedAbsent{host: h} }

func (h *interruptedHost) GetFiles(domain.VaultID) ports.Files { return interruptedFiles{host: h} }

func (h *interruptedHost) GetTransfers(domain.VaultID) ports.Transfers {
	return interruptedTransfers{host: h}
}

type interruptedStore struct {
	ports.Store
	host *interruptedHost
}

func (s interruptedStore) Write(ctx context.Context, name string, content []byte) error {
	if err := s.host.countStep(); err != nil {
		return err
	}
	return s.Store.Write(ctx, name, content)
}

func (s interruptedStore) Delete(ctx context.Context, name string) error {
	if err := s.host.countStep(); err != nil {
		return err
	}
	return s.Store.Delete(ctx, name)
}

type interruptedAbsent struct {
	ports.Absent
	host *interruptedHost
}

func (a interruptedAbsent) ListAbsentFiles(context.Context) ([]sdkhost.AbsentFile, error) {
	return slices.Clone(a.host.listed), nil
}

type interruptedFiles struct {
	ports.Files
	host *interruptedHost
}

func (f interruptedFiles) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	if f.host.isListed(path) {
		return domain.FileStat{}, sdkhost.ErrFileAbsent
	}
	return domain.FileStat{}, sdkhost.ErrNotExist
}

type interruptedTransfers struct {
	ports.Transfers
	host *interruptedHost
}

func (t interruptedTransfers) RemoveFile(_ context.Context, path string, _ *domain.FileStat) (sdkhost.RemoveFileResult, error) {
	if err := t.host.countStep(); err != nil {
		return sdkhost.RemoveFileResult{}, err
	}
	t.host.listed = slices.DeleteFunc(t.host.listed, func(one sdkhost.AbsentFile) bool { return one.Path == path })
	return sdkhost.RemoveFileResult{}, nil
}

func newInterruptedHost(t *testing.T) *interruptedHost {
	t.Helper()
	host := &interruptedHost{Host: storetest.NewHost(vaultID), steps: unlimitedSteps}
	links := hoststore.NewLinks(hoststore.New(host))
	var records []transfer.FileRecord
	for i, path := range []string{"Harvest.csv", "Trips/Map.pdf"} {
		records = append(records, transfer.FileRecord{FileID: fileID(i), Path: path, BaseHash: path, Size: 4})
		host.listed = append(host.listed, sdkhost.AbsentFile{Path: path, Hash: path, Size: 4})
	}
	if err := links.WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00", ServerSeq: 7}); err != nil {
		t.Fatal(err)
	}
	if err := links.WriteRecords(t.Context(), vaultID, records); err != nil {
		t.Fatal(err)
	}
	host.Stores[vaultID].Files["feed.json"] = []byte("{}")
	host.Stores[vaultID].Files["notes.json"] = []byte("{}")
	return host
}

func (h *interruptedHost) forgetVault(t *testing.T, steps int) error {
	t.Helper()
	h.steps = steps
	defer func() { h.steps = unlimitedSteps }()
	return hoststore.NewLinks(hoststore.New(h)).ForgetVault(t.Context(), vaultID)
}

func (h *interruptedHost) findRemovals(t *testing.T, records []transfer.FileRecord) []transfer.FileRecord {
	t.Helper()
	detect := localchanges.NewDetectMoves(localchanges.DetectDeps{
		Host: h, State: hoststore.NewProgress(hoststore.New(h)), Clock: stacktest.NewClock(stacktest.GetStart()),
		Delay: func() time.Duration { return 0 },
	})
	scan, err := detect.Execute(t.Context(), transfer.ScanInput{VaultID: vaultID, Records: records}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return scan.Removals
}

func TestForgetVault_ProducesNoRemovalsToSendWhenInterrupted(t *testing.T) {
	for steps := 0; ; steps++ {
		host := newInterruptedHost(t)
		err := host.forgetVault(t, steps)
		if err == nil {
			return
		}
		if !errors.Is(err, errInterrupted) {
			t.Fatal(err)
		}
		links := hoststore.NewLinks(hoststore.New(host))
		link, err := links.ReadLink(t.Context(), vaultID)
		if err != nil {
			t.Fatalf("after %d steps: %v", steps, err)
		}
		records, err := links.ReadRecords(t.Context(), vaultID)
		if err != nil {
			t.Fatal(err)
		}

		if removals := host.findRemovals(t, records); len(removals) != 0 {
			t.Errorf("after %d steps the removals to send = %+v, want none", steps, removals)
		}
		if len(records) == 0 && link.ServerSeq != 0 {
			t.Errorf("after %d steps the vault has no records and the position %d, want 0", steps, link.ServerSeq)
		}
		files := host.Stores[vaultID].Files
		if files["feed.json"] != nil && files["notes.json"] == nil {
			t.Errorf("after %d steps the vault has the feed position without the sightings, so a change can be missed", steps)
		}
	}
}
