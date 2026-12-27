package container_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// A window serves the recipes of its index. An installation with no search source has fitted none, so the
// list is empty, and a recipe it does not hold deletes nothing.
func TestAWindowServesTheRecipesOfItsIndex(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    indexfile.GetPath(t),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, nil)
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "alpha", false); err != nil {
		t.Fatal(err)
	}
	installation, err := cfg.OpenWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), container.WindowRequest{Vault: getVaultToShow(t, cfg.Config), Out: os.Stderr})
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)
	server := httptest.NewServer(installation.NewHandler(http.NotFoundHandler(), numenv1connect.VectorRecipeServiceName))
	defer server.Close()
	client := numenv1connect.NewVectorRecipeServiceClient(server.Client(), server.URL)

	listed, err := client.ListVectorRecipes(t.Context(), connect.NewRequest(&v1.ListVectorRecipesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := listed.Msg.GetRecipes(); len(got) != 0 {
		t.Errorf("an index no source was fitted to lists %v", got)
	}
	deleted, err := client.DeleteVectorRecipe(t.Context(), connect.NewRequest(&v1.DeleteVectorRecipeRequest{Recipe: "absent|int8@0.4"}))
	if err != nil || deleted.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("deleting a recipe the index does not hold answered %v, %v", deleted, err)
	}
}
