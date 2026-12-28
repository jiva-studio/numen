package dropdownload_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/dropdownload"
)

const phone domain.VaultID = "Phone"

const guidePath = "Books/Guide.pdf"

type eviction struct{ path, hash string }

// stubVault is the host, the listed files and the records of one vault. It has no way to write a record.
type stubVault struct {
	ports.Host
	ports.Absent
	ports.Records

	records   []transfer.FileRecord
	readErr   error
	evictErr  error
	evictions []eviction
}

func (v *stubVault) ReadRecords(_ context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	if id != phone {
		return nil, nil
	}
	return v.records, v.readErr
}

func (v *stubVault) GetAbsent(id domain.VaultID) ports.Absent {
	if id != phone {
		return nil
	}
	return v
}

func (v *stubVault) EvictFile(_ context.Context, path, hash string) error {
	v.evictions = append(v.evictions, eviction{path: path, hash: hash})
	return v.evictErr
}

func newSyncedVault() *stubVault {
	return &stubVault{records: []transfer.FileRecord{
		{Path: "Books/Atlas.pdf", BaseHash: "atlas"}, {Path: guidePath, BaseHash: "guide", SentHash: "sent"},
	}}
}

func (v *stubVault) drop(t *testing.T, path string) error {
	t.Helper()
	return dropdownload.NewDropDownload(dropdownload.Deps{Host: v, State: v}).Execute(t.Context(), phone, path)
}

func TestDropDownload_EvictsTheFileOnlyWithTheContentTheServerHas(t *testing.T) {
	v := newSyncedVault()

	if err := v.drop(t, guidePath); err != nil {
		t.Fatal(err)
	}

	if want := []eviction{{path: guidePath, hash: "guide"}}; !slices.Equal(v.evictions, want) {
		t.Errorf("evictions = %+v, want %+v: the host frees the bytes only while the file has the synced content", v.evictions, want)
	}
}

func TestDropDownload_ReturnsErrChangedForAFileTheHostDoesNotEvict(t *testing.T) {
	v := newSyncedVault()
	v.evictErr = host.ErrChanged

	if err := v.drop(t, guidePath); !errors.Is(err, dropdownload.ErrChanged) {
		t.Errorf("error = %v, want ErrChanged", err)
	}
}

func TestDropDownload_EvictsNoFileItCannotFindInTheRecords(t *testing.T) {
	unread := errors.New("files.json is damaged")
	for name, test := range map[string]struct {
		path    string
		readErr error
		want    error
	}{
		"a file that is not synced":   {path: "Books/New.pdf", want: host.ErrNotExist},
		"records that cannot be read": {path: guidePath, readErr: unread, want: unread},
	} {
		t.Run(name, func(t *testing.T) {
			v := newSyncedVault()
			v.readErr = test.readErr

			if err := v.drop(t, test.path); !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
			if len(v.evictions) != 0 {
				t.Errorf("evictions = %+v, want none", v.evictions)
			}
		})
	}
}
