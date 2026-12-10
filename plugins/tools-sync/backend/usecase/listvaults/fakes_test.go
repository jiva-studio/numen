package listvaults

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domaintransfer "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type fakeAbsent struct {
	files []host.AbsentFile
	err   error
}

func (f *fakeAbsent) PutAbsentFiles(context.Context, []host.AbsentFile) error { return nil }
func (f *fakeAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return f.files, f.err
}
func (f *fakeAbsent) FillFile(context.Context, string, string) error { return nil }
func (f *fakeAbsent) EvictFile(context.Context, string, string) error {
	return nil
}

type fakeHost struct {
	vaults  []domain.Vault
	err     error
	absents map[domain.VaultID]*fakeAbsent
}

func (h *fakeHost) GetVaults(context.Context) ([]domain.Vault, error) {
	if h.err != nil {
		return nil, h.err
	}
	return slices.Clone(h.vaults), nil
}

func (h *fakeHost) GetFiles(domain.VaultID) ports.Files { return nil }

func (h *fakeHost) GetAbsent(id domain.VaultID) ports.Absent {
	if a, ok := h.absents[id]; ok {
		return a
	}
	return &fakeAbsent{}
}

func (h *fakeHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (h *fakeHost) Store(domain.VaultID) ports.Store            { return nil }

type fakeState struct {
	links      map[domain.VaultID]vaultlink.Link
	linkErrs   map[domain.VaultID]error
	records    map[domain.VaultID][]domaintransfer.FileRecord
	recordErrs map[domain.VaultID]error
}

func (s *fakeState) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := s.linkErrs[id]; ok {
		return vaultlink.Link{}, err
	}
	link, ok := s.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (s *fakeState) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	s.links[id] = link
	return nil
}

func (s *fakeState) UpdateLink(ctx context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	link, err := s.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	if err := change(&link); err != nil {
		return err
	}
	return s.WriteLink(ctx, id, link)
}

func (s *fakeState) ReadRecords(_ context.Context, id domain.VaultID) ([]domaintransfer.FileRecord, error) {
	if err, ok := s.recordErrs[id]; ok {
		return nil, err
	}
	return s.records[id], nil
}

func (s *fakeState) WriteRecords(_ context.Context, id domain.VaultID, records []domaintransfer.FileRecord) error {
	s.records[id] = records
	return nil
}

type fakeProgress struct {
	statuses   map[domain.VaultID]ports.Status
	statusErrs map[domain.VaultID]error
}

func (p *fakeProgress) ReadStatus(_ context.Context, id domain.VaultID) (ports.Status, error) {
	if err, ok := p.statusErrs[id]; ok {
		return ports.Status{}, err
	}
	return p.statuses[id], nil
}

func (p *fakeProgress) WriteStatus(_ context.Context, id domain.VaultID, status ports.Status) error {
	p.statuses[id] = status
	return nil
}

type fakeLocker struct{ locked map[domain.VaultID]bool }

func (l *fakeLocker) LockVault(context.Context, domain.VaultID) (func(), error) {
	return func() {}, nil
}

func (l *fakeLocker) IsLocked(id domain.VaultID) bool { return l.locked[id] }

type fakeCrypto struct {
	openFn func(dataContext, sealed []byte) ([]byte, error)
}

func (c *fakeCrypto) SealData(_ context.Context, _, plain []byte) ([]byte, error) {
	return slices.Clone(plain), nil
}

func (c *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if c.openFn != nil {
		return c.openFn(dataContext, sealed)
	}
	return slices.Clone(sealed), nil
}

type fakeCloudVaults struct {
	usage     []vaultlink.VaultUsage
	err       error
	usageCall int
}

func (c *fakeCloudVaults) GetUsage(context.Context) ([]vaultlink.VaultUsage, error) {
	c.usageCall++
	return c.usage, c.err
}

func (c *fakeCloudVaults) Delete(context.Context, []byte, []byte, []byte) error { return c.err }

type fakePausedStore struct {
	pending  map[domain.VaultID]*domaintransfer.PausedRemovals
	readErr  error
	readErrs map[domain.VaultID]error
}

func (p *fakePausedStore) ReadPending(_ context.Context, id domain.VaultID) (*domaintransfer.PausedRemovals, error) {
	if p.readErr != nil {
		return nil, p.readErr
	}
	if err, ok := p.readErrs[id]; ok {
		return nil, err
	}
	return p.pending[id], nil
}

func (p *fakePausedStore) WritePending(_ context.Context, id domain.VaultID, state domaintransfer.PausedRemovals) error {
	copied := state
	p.pending[id] = &copied
	return nil
}

func (p *fakePausedStore) DeletePending(_ context.Context, id domain.VaultID) error {
	delete(p.pending, id)
	return nil
}

type fakeDownloads struct {
	entries map[domain.VaultID][]domaintransfer.DownloadEntry
	err     error
}

func (d *fakeDownloads) ReadDownloads(_ context.Context, id domain.VaultID) ([]domaintransfer.DownloadEntry, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.entries[id], nil
}

func (d *fakeDownloads) WriteDownloads(context.Context, domain.VaultID, []domaintransfer.DownloadEntry) error {
	return nil
}

type fakeUploads struct {
	entries map[domain.VaultID][]domaintransfer.UploadEntry
	err     error
}

func (u *fakeUploads) ReadUploads(_ context.Context, id domain.VaultID) ([]domaintransfer.UploadEntry, error) {
	if u.err != nil {
		return nil, u.err
	}
	return u.entries[id], nil
}

func (u *fakeUploads) WriteUploads(context.Context, domain.VaultID, []domaintransfer.UploadEntry) error {
	return nil
}
