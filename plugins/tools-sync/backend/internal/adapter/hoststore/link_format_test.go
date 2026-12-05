package hoststore_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newFullLink() vaultlink.Link {
	return vaultlink.Link{
		Server:         publicServer,
		RemoteVaultID:  "ab",
		SealedKey:      []byte{1},
		LaterKeys:      []vaultlink.SealedKey{{Epoch: 2, Sealed: []byte{2}}},
		CatalogName:    "cat",
		ServerSeq:      9,
		HighSeq:        11,
		FeedCursor:     vaultlink.FeedCursor{FeedID: "f", Seq: 5},
		RestoreEpochID: []byte{3},
		Recovery:       &vaultlink.RecoveryProgress{Pending: [][]byte{{4}}},
		Removed:        []vaultlink.RemovedFile{{FileID: []byte{5}, Path: "r.md", HeadRev: []byte{6}, Version: 7, RemovedAt: 8}},
		Retired:        []vaultlink.RetiredFile{{FileID: []byte{9}, Version: 10, RemovedAt: 11}},
		Kind:           vaultlink.KindReceived,
		Received: &vaultlink.ShareRecord{
			ShareRootID: "sr", OwnerRoot: []byte{1}, OwnerChain: []byte{2}, SealedKeys: []byte{3}, ServerVersion: 4, HeadID: []byte{5},
			VaultID: []byte{6}, Epoch: 7, KeyCommitment: []byte{8}, Name: "n", IsEnded: true,
			Seen: map[string]vaultlink.SeenRevision{"aa": {RevID: []byte{9}, Version: 10}},
		},
		UploadFailures: []vaultlink.UploadFailure{{Path: "u.bin", Hash: "h", Reason: "denied", FailedAt: 12}},
	}
}

const (
	fullLinkJSON = `{"server":"https://sync.numen.md","remoteVaultId":"ab","sealedKey":"AQ==","laterKeys":[{"epoch":2,"sealed":"Ag=="}],` +
		`"catalogName":"cat","serverSeq":9,"highSeq":11,"feedCursor":{"feedId":"f","seq":5},"restoreEpochId":"Aw==",` +
		`"recovery":{"pending":["BA=="]},"removed":[{"fileId":"BQ==","path":"r.md","headRev":"Bg==","version":7,"removedAt":8}],` +
		`"retired":[{"fileId":"CQ==","version":10,"removedAt":11}],"kind":"received",` +
		`"received":{"shareRootId":"sr","ownerRoot":"AQ==","ownerChain":"Ag==","sealedKeys":"Aw==","serverVersion":4,"headId":"BQ==",` +
		`"vaultId":"Bg==","epoch":7,"keyCommitment":"CA==","name":"n","isEnded":true,"seen":{"aa":{"revId":"CQ==","version":10}}},` +
		`"uploadFailures":[{"path":"u.bin","hash":"h","reason":"denied","failedAt":12}]}`
	minimalLinkJSON = `{"server":"https://sync.numen.md","remoteVaultId":"00","sealedKey":null,"catalogName":"","serverSeq":0,"feedCursor":{"feedId":"","seq":0}}`
)

func TestLinks_WritesTheLinkAsAJSONFile(t *testing.T) {
	for name, tc := range map[string]struct {
		link vaultlink.Link
		want string
	}{
		"a link that holds every field":        {link: newFullLink(), want: fullLinkJSON},
		"a link that holds the first key only": {link: vaultlink.Link{RemoteVaultID: "00"}, want: minimalLinkJSON},
	} {
		t.Run(name, func(t *testing.T) {
			vault := hosttest.CreateOnDisk(t, vaultName, nil)
			host := synctest.Host{Root: vault}
			id := vault.Vault().ID
			links := hoststore.NewLinks(hoststore.New(host).WithServer(publicServer))

			if err := links.WriteLink(t.Context(), id, tc.link); err != nil {
				t.Fatal(err)
			}

			got, err := host.Store(id).Read(t.Context(), "link.json")
			if err != nil || string(got) != tc.want {
				t.Errorf("link.json = %s, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestLinks_ReadsTheLinkFromAJSONFile(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	host := synctest.Host{Root: vault}
	id := vault.Vault().ID
	if err := host.Store(id).Write(t.Context(), "link.json", []byte(fullLinkJSON)); err != nil {
		t.Fatal(err)
	}

	got, err := hoststore.NewLinks(hoststore.New(host).WithServer(publicServer)).ReadLink(t.Context(), id)

	if want := newFullLink(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ReadLink = %+v, %v, want %+v", got, err, want)
	}
}

func TestLinks_KeepsTheTimeOfAFloorThroughAWriteAndARead(t *testing.T) {
	start := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)
	link := vaultlink.Link{RemoteVaultID: "00"}
	link.AddRetired(vaultlink.CreateRetiredFile([]byte{1}, 3, start))
	link.AddRemoved(vaultlink.CreateRemovedFile([]byte{2}, "Draft.md", nil, 4, start))
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	id := vault.Vault().ID
	links := hoststore.NewLinks(hoststore.New(synctest.Host{Root: vault}))
	if err := links.WriteLink(t.Context(), id, link); err != nil {
		t.Fatal(err)
	}

	restored, err := links.ReadLink(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	restored.PruneFloors(start.Add(vaultlink.FloorRetention))
	if restored.GetFloor([]byte{1}) != 3 || restored.GetFloor([]byte{2}) != 4 {
		t.Fatalf("floors = %d and %d at the last moment of the retention, want 3 and 4", restored.GetFloor([]byte{1}), restored.GetFloor([]byte{2}))
	}
	restored.PruneFloors(start.Add(vaultlink.FloorRetention + time.Second))
	if restored.GetFloor([]byte{1}) != 0 || restored.GetFloor([]byte{2}) != 0 {
		t.Errorf("floors = %d and %d one second after the retention, want both dropped: the saved time was lost", restored.GetFloor([]byte{1}), restored.GetFloor([]byte{2}))
	}
}
