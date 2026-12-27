package editor_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

func TestTheWindowWritesAVaultThePluginNoLongerManages(t *testing.T) {
	t.Parallel()
	const manager = "md.numen.sync"
	f := openTwoVaultsWith(t, container.Config.OpenEditor)
	stream, isDone := f.watchWindowClose(t)
	defer isDone()
	f.respondToAllFlushes(t, stream)
	list := container.GetPluginEndpoint(f.cfg.Endpoints).GetPluginVaultList()
	ctx := vaultdomain.WithCaller(t.Context(), manager)
	food, err := list.AddVault(ctx, t.TempDir(), "Food", manager)
	if err != nil {
		t.Fatal(err)
	}
	if err := list.OpenVault(ctx, food.ID); err != nil {
		t.Fatal(err)
	}
	if err := vaultdomain.CheckWrite(t.Context(), f.installation.GetCurrentVault()); err == nil {
		t.Fatal("the window may write the vault the plugin manages")
	}

	if _, err := list.AddVault(ctx, food.Path, food.Name, ""); err != nil {
		t.Fatal(err)
	}

	shown := f.installation.GetCurrentVault()
	if err := vaultdomain.CheckWrite(t.Context(), shown); err != nil || shown.ID != food.ID {
		t.Errorf("the window shows %+v and a write gives %v, want %s and the write allowed", shown, err, food.ID)
	}
}
