package container

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func TestDeletingTheIdentityKeepsTheAbsentFiles(t *testing.T) {
	t.Parallel()
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	home, registry := domain.Vault{ID: "01VAULT0000000000000000000"}, db.Vaults().AbsentFiles()
	guide := vault.AbsentFile{
		Path: "Books/Guide.pdf", Size: 1 << 20, Mtime: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC), Hash: "ab12", Provider: syncPluginID,
	}
	if err := registry.PutAbsentFiles(t.Context(), home, []vault.AbsentFile{guide}); err != nil {
		t.Fatal(err)
	}
	keys := memoryKeys{}
	res := &Resources{Stores: identity.Stores{Keys: keys, Chains: &memoryChain{}, Progress: identity.NewProgress()}, links: devicelink.NewLinks()}
	wiring := vaultwiring.Parts{Clock: testsupport.NewClockAt(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)), AbsentFiles: registry}
	use := openIdentityUseCases(pluginInstall{Keys: identity.SharedKeys{Store: keys}}, wiring, res, nil)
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

	if listed, err := registry.ListAbsentFiles(t.Context(), home); err != nil || len(listed) != 1 || listed[0] != guide {
		t.Errorf("the vault lists %+v (%v), want %+v", listed, err, guide)
	}
}
