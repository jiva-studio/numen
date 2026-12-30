package syncvault

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/prepare"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/changes"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/report"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/sharekeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/unrestored"
)

// passFixture is a pass over one vault through the real steps, over fakes of the stores and of the server.
type passFixture struct {
	use        *SyncVault
	p          *pass
	sweep      *syncvaulttest.Sweep
	pauses     *syncvaulttest.Pauses
	pull       *syncvaulttest.Pull
	scan       *syncvaulttest.Scan
	detect     *syncvaulttest.Detect
	commit     *syncvaulttest.Commit
	recoverAcc *syncvaulttest.AccountRecover
	recoverVlt *syncvaulttest.VaultRecover
	shares     *syncvaulttest.SharesReader
	rewrap     *syncvaulttest.Rewrap
	rotate     *syncvaulttest.Rotate
	state      *syncvaulttest.State
	progress   *syncvaulttest.Progress
	health     *syncvaulttest.Health
	clock      *syncvaulttest.Clock
	warned     []error
	epochs     *syncvaulttest.Epochs
	transfers  *syncvaulttest.HostTransfers
	internal   *syncvaulttest.Internal
	files      *syncvaulttest.HostFiles
	vaultKey   *syncvaulttest.VaultKey
	unrestored *syncvaulttest.UnrestoredStore
	fileList   *statedTimes
}

func newPassFixture(t *testing.T) *passFixture {
	t.Helper()
	f := &passFixture{
		sweep: &syncvaulttest.Sweep{}, pauses: &syncvaulttest.Pauses{}, pull: &syncvaulttest.Pull{Result: restore.PullResult{Verdict: restore.Same}},
		scan: &syncvaulttest.Scan{}, detect: &syncvaulttest.Detect{}, internal: &syncvaulttest.Internal{}, commit: &syncvaulttest.Commit{},
		recoverAcc: &syncvaulttest.AccountRecover{}, recoverVlt: &syncvaulttest.VaultRecover{}, shares: &syncvaulttest.SharesReader{}, rewrap: &syncvaulttest.Rewrap{}, rotate: &syncvaulttest.Rotate{},
		state: &syncvaulttest.State{Link: vaultlink.Link{
			RemoteVaultID: hex.EncodeToString(bytes.Repeat([]byte{0xab}, 16)), SealedKey: bytes.Repeat([]byte{0x11}, 32), ServerSeq: 10,
		}},
		progress: &syncvaulttest.Progress{}, health: syncvaulttest.NewHealth(),
		clock: &syncvaulttest.Clock{Time: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)}, epochs: &syncvaulttest.Epochs{},
		transfers: &syncvaulttest.HostTransfers{Ranges: map[string]host.ByteRange{}, ReadErr: map[string]error{}},
		vaultKey:  &syncvaulttest.VaultKey{}, unrestored: &syncvaulttest.UnrestoredStore{}, fileList: &statedTimes{},
		files: &syncvaulttest.HostFiles{Stats: map[string]domain.FileStat{}, StatErr: map[string]error{}},
	}
	f.use = f.newSyncVault()
	f.p = f.newPass()
	return f
}

func (f *passFixture) newSyncVault() *SyncVault {
	reports := report.NewReporter(f.health, &syncvaulttest.Subscription{State: subscriptiondomain.State{Phase: subscriptiondomain.PhaseReadOnly}}, accountprotocol.AccountPluginID)
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: f.shares, Rewrap: f.rewrap, Rotate: f.rotate, Health: f.health})
	steps := Steps{
		Prepare: prepare.NewPrepare(prepare.Deps{
			Sweep: f.sweep, Pauses: f.pauses, Pull: f.pull, Epochs: f.epochs, RecoverAccount: f.recoverAcc, Keys: sameKeys{}, RecoverVault: f.recoverVlt,
			Settle: reports, Health: f.health,
			Unrestored: unrestored.NewReportUnrestoredFiles(unrestored.Deps{Unrestored: f.unrestored, Records: f.state, Health: f.health, Clock: f.clock}),
		}),
		Keys:     keys,
		VaultKey: f.vaultKey,
		Push: push.NewPush(push.Deps{
			State: f.state, Crypto: &syncvaulttest.Crypto{}, Host: &syncvaulttest.Host{Files: f.files, Transfers: f.transfers}, Clock: f.clock,
			Changes: changes.NewReadChanges(changes.Deps{State: f.state, Scan: f.scan, Detect: f.detect, Internal: f.internal}),
			Guard:   &syncvaulttest.Guard{Verdict: transfer.Go}, Move: &syncvaulttest.Move{}, Remove: &syncvaulttest.Remove{}, Keys: keys,
			Commit: push.NewLoggedCommitter(f.commit, func(_ string, err error) { f.warned = append(f.warned, err) }),
		}),
		Pull: f.pull, Reports: passReports{Reporter: reports, statedTimes: f.fileList},
	}
	return NewSyncVault(Deps{Links: f.state, Progress: f.progress, Clock: f.clock, Steps: steps})
}

func (f *passFixture) newPass() *pass {
	return &pass{id: domain.VaultID("vault-1"), authors: trust.Authors{}, shares: nil, conflicts: nil, resolved: 0, unverified: 0, sent: nil, startedAt: f.clock.Time}
}

func (f *passFixture) addSmallFile(filePath string, content []byte) {
	f.transfers.Ranges[filePath] = host.ByteRange{Content: content, Stat: domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)}}
}

// sameKeys is a vault whose keys match the catalog of the server.
type sameKeys struct{}

func (sameKeys) Execute(context.Context, domain.VaultID) (bool, error) { return false, nil }
