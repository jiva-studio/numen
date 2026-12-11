package container

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

const otherProviderID = "md.numen.tools.cloud-files"

type listedPlugins struct {
	installedPlugins
	plugins []manifest.DiscoveredPlugin
}

func (l listedPlugins) ListPlugins() []manifest.DiscoveredPlugin { return l.plugins }

func newDiscoveredPlugin(id string, requires ...string) manifest.DiscoveredPlugin {
	return manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id, Backend: manifest.Backend{Requires: requires}}}
}

func TestDeletingTheIdentityRemovesTheAbsentFilesOfTheProvidersThatRequireItInEveryVault(t *testing.T) {
	t.Parallel()
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	firstVault, secondVault := domain.Vault{ID: "01VAULT0000000000000000000"}, domain.Vault{ID: "01VAULT0000000000000000001"}
	entry := func(path, provider string) vault.AbsentFile {
		return vault.AbsentFile{Path: path, Size: 1 << 20, Mtime: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC), Hash: "ab12", Provider: provider}
	}
	for _, v := range []domain.Vault{firstVault, secondVault} {
		rows := []vault.AbsentFile{entry("Books/Guide.pdf", syncPluginID), entry("Videos/Talk.mp4", otherProviderID)}
		if err := db.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), v, rows); err != nil {
			t.Fatal(err)
		}
	}
	keys := memoryKeys{}
	res := &Resources{Stores: identity.Stores{Keys: keys, Chains: &memoryChain{}, Progress: identity.NewProgress()}, links: devicelink.NewLinks()}
	exec := &PluginExecution{Runtime: pluginRuntime{Listing: listedPlugins{plugins: []manifest.DiscoveredPlugin{
		newDiscoveredPlugin(syncPluginID, manifest.RequirementIdentity), newDiscoveredPlugin(otherProviderID),
	}}}}
	wiring := vaultwiring.Parts{Clock: testsupport.NewClockAt(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)), AbsentFiles: db.Vaults().AbsentFiles()}
	use := openWindowIdentityUseCases(pluginInstall{Keys: identity.SharedKeys{Store: keys}}, exec, wiring, res, nil)
	words, err := use.Identity.GenerateWords.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := use.Identity.Create.Execute(t.Context(), words); err != nil {
		t.Fatal(err)
	}

	if err := use.Identity.Delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	for _, v := range []domain.Vault{firstVault, secondVault} {
		rows, err := db.Vaults().AbsentFiles().ListAbsentFiles(t.Context(), v)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Provider != otherProviderID {
			t.Errorf("vault %s lists %+v, want only the file of the provider that needs no identity", v.ID, rows)
		}
	}
}
