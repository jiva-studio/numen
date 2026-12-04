package share

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

// accountCrypto seals the way the host does: SealForPlugin under the keys of the account.
type accountCrypto struct{ keys identity.AccountKeys }

func (c accountCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	return c.keys.SealForPlugin(rand.Reader, domainshare.PluginID, dataContext, plain)
}

func (c accountCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	return c.keys.OpenForPlugin(domainshare.PluginID, dataContext, sealed)
}

func TestShareLogEntries_KeepTheOwnerBodyOfAMemberChangeAtMost2KiBAfter300Changes(t *testing.T) {
	env := newShareEnv(t)
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	env.deps.Read.Crypto = accountCrypto{keys: keys}
	newOwnerLog(t, env)
	var fingerprints []string
	for i := range 150 {
		chain, code := makeReaderAccount(t)
		label := fmt.Sprintf("%03d", i) + strings.Repeat("<", 197)
		if _, err := NewAddReader(env.deps.wire()).Execute(t.Context(), AddReaderInput{
			VaultID: unitShareVault, Folder: "Food", Code: code, Label: label,
		}); err != nil {
			t.Fatalf("add reader %d: %v", i, err)
		}
		fingerprints = append(fingerprints, chain.Root().Fingerprint().String())
	}
	for i := range 150 {
		if err := NewRemoveReader(env.deps.wire()).Execute(t.Context(), unitShareVault, "Food", fingerprints[i]); err != nil {
			t.Fatalf("remove reader %d: %v", i, err)
		}
	}
	at := domainshare.FolderRef{Vault: unitShareVault, Folder: "Food", Missing: domainshare.ErrNotShared}
	if _, err := newWriter(env.deps).Change(t.Context(), at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		return newRotation(env.deps).Prepare(t.Context(), root, nil)
	}); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	counts := map[domainshare.LogKind]int{}
	for _, entry := range env.shares.appended {
		counts[entry.Kind]++
		if len(entry.OwnerBody) > syncprotocol.MaxEncMemberOwnerBody {
			t.Errorf("owner body of entry %d, kind %d, is %d bytes, want at most %d", entry.Version, entry.Kind, len(entry.OwnerBody), syncprotocol.MaxEncMemberOwnerBody)
		}
	}
	if counts[domainshare.LogAddReader] != 150 || counts[domainshare.LogRemoveReader] != 150 || counts[domainshare.LogRotate] != 1 {
		t.Errorf("entries by kind = %v, want 150 adds, 150 removals and 1 rotation", counts)
	}
}
