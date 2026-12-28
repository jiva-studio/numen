package synctest

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
)

func (c *Computer) NewSyncVaultOver(revisions stacktest.Revisions) *syncvault.SyncVault {
	return c.NewSyncVaultOverHistory(cloud.NewRevisions(revisions))
}

// NewSyncVaultOverHistory returns the pass of the computer with every read and commit of revisions going through revisions.
func (c *Computer) NewSyncVaultOverHistory(revisions ports.RevisionHistory) *syncvault.SyncVault {
	deps, wired := c.SyncDeps(), c.WireDeps()
	deps.Shares.Revisions, deps.Recovery.Revisions, wired.Uploads.Revisions, wired.Pull.Revisions = revisions, revisions, revisions, revisions
	return assembly.NewSyncVault(deps, wired)
}
