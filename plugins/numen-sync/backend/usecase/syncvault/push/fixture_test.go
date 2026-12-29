package push

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/changes"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

const vaultID = domain.VaultID("vault-1")

// refresh reads the shares again as the keys of a pass do.
type refresh struct{ shares *syncvaulttest.SharesReader }

func (r refresh) Refresh(ctx context.Context, id domain.VaultID) ([]share.Root, error) {
	return r.shares.Execute(ctx, id)
}

type fixture struct {
	use       *Push
	p         *pass
	scan      *syncvaulttest.Scan
	detect    *syncvaulttest.Detect
	move      *syncvaulttest.Move
	remove    *syncvaulttest.Remove
	guard     *syncvaulttest.Guard
	commit    *syncvaulttest.Commit
	shares    *syncvaulttest.SharesReader
	state     *syncvaulttest.State
	clock     *syncvaulttest.Clock
	crypto    *syncvaulttest.Crypto
	files     *syncvaulttest.HostFiles
	transfers *syncvaulttest.HostTransfers
	internal  *syncvaulttest.Internal
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		scan: &syncvaulttest.Scan{}, detect: &syncvaulttest.Detect{}, internal: &syncvaulttest.Internal{}, move: &syncvaulttest.Move{}, remove: &syncvaulttest.Remove{},
		guard: &syncvaulttest.Guard{}, commit: &syncvaulttest.Commit{}, shares: &syncvaulttest.SharesReader{},
		state: &syncvaulttest.State{Link: vaultlink.Link{
			RemoteVaultID: hex.EncodeToString(bytes.Repeat([]byte{0xab}, 16)), SealedKey: bytes.Repeat([]byte{0x11}, 32), ServerSeq: 10,
		}},
		clock:     &syncvaulttest.Clock{Time: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)},
		crypto:    &syncvaulttest.Crypto{},
		files:     &syncvaulttest.HostFiles{Stats: map[string]domain.FileStat{}, StatErr: map[string]error{}},
		transfers: &syncvaulttest.HostTransfers{Ranges: map[string]host.ByteRange{}, ReadErr: map[string]error{}},
	}
	f.use = NewPush(Deps{
		State: f.state, Crypto: f.crypto, Host: &syncvaulttest.Host{Files: f.files, Transfers: f.transfers}, Clock: f.clock,
		Changes: changes.NewReadChanges(changes.Deps{State: f.state, Scan: f.scan, Detect: f.detect, Internal: f.internal}),
		Guard:   f.guard, Move: f.move, Remove: f.remove, Commit: f.commit, Keys: refresh{shares: f.shares},
	})
	f.p = newPass(vaultID, nil, nil)
	return f
}

func (f *fixture) addSmallFile(filePath string, content []byte) {
	f.transfers.Ranges[filePath] = host.ByteRange{
		Content: content,
		Stat:    domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)},
	}
}

func (f *fixture) openVault(t *testing.T) (transfer.Vault, error) {
	t.Helper()
	return openVault(t.Context(), f.state, f.crypto, vaultID)
}
