package listheads

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type keyList struct {
	keys  []vaultlink.VaultKey
	err   error
	asked [][]byte
}

func (l *keyList) Execute(_ context.Context, remoteID []byte) ([]vaultlink.VaultKey, error) {
	l.asked = append(l.asked, remoteID)
	return l.keys, l.err
}

type headList struct {
	heads []restore.Head
	err   error
	asked []transfer.Vault
}

func (l *headList) Execute(_ context.Context, vault transfer.Vault) ([]restore.Head, error) {
	l.asked = append(l.asked, vault)
	return l.heads, l.err
}

func createKey(fill byte) []byte { return bytes.Repeat([]byte{fill}, keySize) }

func TestListHeads_ReadsTheHeadsWithTheKeysOfEveryEpoch(t *testing.T) {
	t.Parallel()
	id := bytes.Repeat([]byte{0x0d}, 16)
	keys := &keyList{keys: []vaultlink.VaultKey{{Epoch: 2, Key: createKey(3)}, {Epoch: 0, Key: createKey(1)}, {Epoch: 1, Key: createKey(2)}}}
	heads := &headList{heads: []restore.Head{{Path: "Soup.md", Hash: "hash-soup"}, {Path: "Travel/Trip.md", Hash: "hash-trip"}}}

	got, err := NewListHeads(Deps{Keys: keys, Heads: heads}).Execute(t.Context(), hex.EncodeToString(id))
	if err != nil {
		t.Fatal(err)
	}

	if want := []ports.Head{{Path: "Soup.md", Hash: "hash-soup"}, {Path: "Travel/Trip.md", Hash: "hash-trip"}}; !slices.Equal(got, want) {
		t.Errorf("heads = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(keys.asked, [][]byte{id}) {
		t.Errorf("the keys were read for %x, want %x", keys.asked, id)
	}
	want := transfer.Vault{ID: id, Key: [keySize]byte(createKey(1)), Later: []transfer.EpochKey{
		{Epoch: 1, Key: [keySize]byte(createKey(2))}, {Epoch: 2, Key: [keySize]byte(createKey(3))},
	}}
	if !reflect.DeepEqual(heads.asked, []transfer.Vault{want}) {
		t.Errorf("the heads were read for %+v, want %+v", heads.asked, want)
	}
}

func TestListHeads_ReadsNoHeadsWithoutTheKeysOfTheVault(t *testing.T) {
	t.Parallel()
	failed := errors.New("the catalog is not available")
	tests := []struct {
		name     string
		remoteID string
		keys     keyList
		want     error
	}{
		{name: "an id that is not hex", remoteID: "not-hex!", keys: keyList{keys: []vaultlink.VaultKey{{Epoch: 0, Key: createKey(1)}}}, want: ErrUnknownRemoteVault},
		{name: "an id that no synced vault has", remoteID: "0b", keys: keyList{err: ErrUnknownRemoteVault}, want: ErrUnknownRemoteVault},
		{name: "an error of the catalog", remoteID: "0b", keys: keyList{err: failed}, want: failed},
		{name: "a key of 31 bytes", remoteID: "0b", keys: keyList{keys: []vaultlink.VaultKey{{Epoch: 0, Key: createKey(1)[1:]}}}, want: ErrUnknownRemoteVault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			heads := &headList{heads: []restore.Head{{Path: "Soup.md"}}}

			got, err := NewListHeads(Deps{Keys: &tt.keys, Heads: heads}).Execute(t.Context(), tt.remoteID)

			if !errors.Is(err, tt.want) || got != nil {
				t.Errorf("ListHeads = (%+v, %v), want no heads and %v", got, err, tt.want)
			}
			if len(heads.asked) != 0 {
				t.Errorf("the heads were read for %+v, want no read", heads.asked)
			}
		})
	}
}

func TestListHeads_ReturnsTheErrorOfReadingTheHeads(t *testing.T) {
	t.Parallel()
	failed := errors.New("the server is not available")
	keys := &keyList{keys: []vaultlink.VaultKey{{Epoch: 0, Key: createKey(1)}}}

	got, err := NewListHeads(Deps{Keys: keys, Heads: &headList{err: failed}}).Execute(t.Context(), "0b")

	if !errors.Is(err, failed) || got != nil {
		t.Errorf("ListHeads = (%+v, %v), want no heads and %v", got, err, failed)
	}
}
