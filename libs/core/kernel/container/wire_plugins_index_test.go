package container

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type indexVaults struct {
	pluginvault.Switch
	vaults []domain.Vault
}

func (l indexVaults) GetVaults() ([]domain.Vault, error) { return l.vaults, nil }

type indexPlugins struct {
	installedPlugins
	enabled map[string]bool
}

func (l indexPlugins) ListPlugins() []manifest.DiscoveredPlugin {
	var out []manifest.DiscoveredPlugin
	for id := range l.enabled {
		out = append(out, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id}})
	}
	return out
}

func (l indexPlugins) IsPluginEnabled(id string) bool { return l.enabled[id] }

func TestSourcesOfADisabledOrRemovedPluginLeaveTheIndex(t *testing.T) {
	ctx := t.Context()
	db, err := index.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsupport.Close(t, db) })
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), nil, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	for _, owner := range []string{"md.numen.on", "md.numen.off", "md.numen.gone"} {
		generation, err := sources.SetEnabled(ctx, v, owner, "texts", true)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256([]byte("Field notes"))
		if err := sources.Publish(ctx, v, pluginindex.PluginPublication{
			Key:        source.PluginKey{Owner: owner, Collection: "texts", GroupID: "one", SourceID: "one"},
			Generation: generation, Revision: 1, Name: "Field notes", Hash: hex.EncodeToString(hash[:]),
		}); err != nil {
			t.Fatal(err)
		}
	}
	lender := hostendpoint.NewLenderWith(hostendpoint.Lent{
		Collections: sources, Vault: &pluginvault.Access{Switch: indexVaults{vaults: []domain.Vault{v}}},
	})
	plugins := pluginIndex{lender: lender}
	installed := indexPlugins{enabled: map[string]bool{"md.numen.on": true, "md.numen.off": false}}
	if err := plugins.removeAbsent(ctx, installed); err != nil {
		t.Fatal(err)
	}
	checkIndexedOwners(ctx, t, db, v, "md.numen.on")
	if err := plugins.RemovePluginSources(ctx, "md.numen.on"); err != nil {
		t.Fatal(err)
	}
	checkIndexedOwners(ctx, t, db, v)
}

func checkIndexedOwners(ctx context.Context, t *testing.T, db *index.DB, v domain.Vault, want ...string) {
	t.Helper()
	files, err := db.Chunks().Sources().GetFileStats(ctx, v.ID, domain.KindPlugin)
	if err != nil {
		t.Fatal(err)
	}
	var owners []string
	for _, file := range files {
		key, _ := source.ParsePluginPath(file.Path)
		owners = append(owners, key.Owner)
	}
	if !slices.Equal(owners, want) {
		t.Errorf("indexed owners %v, want %v", owners, want)
	}
}
