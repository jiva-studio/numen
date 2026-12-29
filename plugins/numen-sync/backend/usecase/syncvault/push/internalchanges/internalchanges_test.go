package internalchanges_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/internalchanges"
)

const (
	mask  = ".numen/demo/*.db"
	atlas = ".numen/demo/atlas.db"
)

type vault struct {
	data  *pulltest.Data
	files *pulltest.Files
	find  *internalchanges.FindChanges
}

func newVault() vault {
	data := &pulltest.Data{
		Entries: []host.VaultData{{Owner: "demo", ID: "atlas", Mask: mask}}, Kept: vaultlink.DataEntries{Masks: []string{mask}},
	}
	files := &pulltest.Files{Stats: map[string]domain.FileStat{}, StatErr: map[string]error{}}
	find := internalchanges.NewFindChanges(internalchanges.Deps{Data: data, Host: &pulltest.Host{Files: files}})
	return vault{data: data, files: files, find: find}
}

func (v vault) add(filePath, hash string) {
	stat := domain.FileStat{Path: filePath, Size: 5, Hash: hash, ModTime: time.Unix(1, 0)}
	v.files.Stats[filePath] = stat
	listed := stat
	listed.Hash = ""
	v.data.Entries[0].Files = append(v.data.Entries[0].Files, listed)
}

func (v vault) execute(t *testing.T, records ...transfer.FileRecord) transfer.InternalChanges {
	t.Helper()
	found, err := v.find.Execute(t.Context(), "v1", records)
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	return found
}

func TestExecute_FindsADeclaredFileThatIsNewOrChanged(t *testing.T) {
	for name, tc := range map[string]struct {
		records []transfer.FileRecord
		want    int
	}{
		"new":       {records: nil, want: 1},
		"changed":   {records: []transfer.FileRecord{{Path: atlas, BaseHash: "old"}}, want: 1},
		"unchanged": {records: []transfer.FileRecord{{Path: atlas, BaseHash: "now"}}, want: 0},
	} {
		t.Run(name, func(t *testing.T) {
			v := newVault()
			v.add(atlas, "now")

			if found := v.execute(t, tc.records...); len(found.Changes) != tc.want || len(found.Removals) != 0 {
				t.Errorf("Execute() = %+v, want %d changes and no removal", found, tc.want)
			}
		})
	}
}

func TestExecute_FindsTheRemovalOfADeclaredFile(t *testing.T) {
	v := newVault()

	found := v.execute(t, transfer.FileRecord{Path: atlas, BaseHash: "old"})

	if len(found.Removals) != 1 || found.Removals[0].Path != atlas {
		t.Errorf("Execute() removals = %+v, want %s", found.Removals, atlas)
	}
}

func TestExecute_RemovesNothingOfAnEntryTheVaultNoLongerDeclares(t *testing.T) {
	v := newVault()
	v.data.Entries = nil

	found := v.execute(t, transfer.FileRecord{Path: atlas, BaseHash: "old"})

	if len(found.Removals)+len(found.Changes) != 0 {
		t.Errorf("Execute() = %+v, want nothing", found)
	}
}

func TestExecute_SendsNothingOfAnEntryNoPullActivated(t *testing.T) {
	v := newVault()
	v.add(atlas, "now")

	v.data.Kept.Masks = nil
	found, err := v.find.Execute(t.Context(), "v1", []transfer.FileRecord{{Path: ".numen/demo/gone.db"}})

	if err != nil || len(found.Removals)+len(found.Changes) != 0 {
		t.Errorf("Execute() = %+v, %v, want nothing", found, err)
	}
}

func TestExecute_WithAFileTheHostRefuses(t *testing.T) {
	v := newVault()
	v.files.StatErr[atlas] = host.ErrOutside

	found, err := v.find.Execute(t.Context(), "v1", []transfer.FileRecord{{Path: atlas}})

	if !errors.Is(err, host.ErrOutside) || len(found.Removals) != 0 {
		t.Errorf("Execute() = %+v, %v, want %v and no removal", found, err, host.ErrOutside)
	}
}

func TestExecute_WithOneDeclaredFileThatCannotBeRead(t *testing.T) {
	v := newVault()
	const locked = ".numen/demo/locked.db"
	v.add(atlas, "now")
	v.add(locked, "now")
	v.files.StatErr[locked] = host.ErrOutside

	found, err := v.find.Execute(t.Context(), "v1", nil)

	if !errors.Is(err, host.ErrOutside) || len(found.Changes) != 1 || found.Changes[0].Path != atlas {
		t.Errorf("Execute() = %+v, %v, want %s and %v", found, err, atlas, host.ErrOutside)
	}
}

func TestExecute_SendsNothingOfAnEntryThatIsOffOrWasOffSinceTheLastPull(t *testing.T) {
	for name, current := range map[string]vaultlink.DataSwitch{
		"off":                    {IsOff: true, Offs: 1},
		"off since and on again": {IsOff: false, Offs: 1},
	} {
		t.Run(name, func(t *testing.T) {
			v := newVault()
			v.add(atlas, "now")
			key := vaultlink.DataKey{Owner: "demo", ID: "atlas"}
			v.data.Kept.Sources = map[string]vaultlink.DataSource{mask: {Key: key, Offs: 0}}
			v.data.Switches = map[vaultlink.DataKey]vaultlink.DataSwitch{key: current}

			found := v.execute(t, transfer.FileRecord{Path: ".numen/demo/gone.db"})

			if len(found.Changes)+len(found.Removals) != 0 {
				t.Errorf("Execute() = %+v, want nothing", found)
			}
		})
	}
}
