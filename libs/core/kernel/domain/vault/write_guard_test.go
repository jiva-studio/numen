package vault_test

import (
	"context"
	"errors"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	syncPlugin  = "md.numen.tools.sync"
	otherPlugin = "md.numen.tools.link"
)

func TestCheckWrite_AllowsAnyCallerToUnmanagedVault(t *testing.T) {
	t.Parallel()
	unmanaged := domain.Vault{}
	for name, ctx := range map[string]context.Context{
		"the window":     t.Context(),
		"sync plugin":    vaultdomain.WithCaller(t.Context(), syncPlugin),
		"another plugin": vaultdomain.WithCaller(t.Context(), otherPlugin),
	} {
		if err := vaultdomain.CheckWrite(ctx, unmanaged); err != nil {
			t.Errorf("%s: error = %v, want none", name, err)
		}
	}
}

func TestCheckWrite_AllowsOnlyTheManagingPluginToAManagedVault(t *testing.T) {
	t.Parallel()
	managed := domain.Vault{ManagedBy: syncPlugin}
	if err := vaultdomain.CheckWrite(vaultdomain.WithCaller(t.Context(), syncPlugin), managed); err != nil {
		t.Errorf("the managing plugin: error = %v, want none", err)
	}
	for name, ctx := range map[string]context.Context{
		"the window":     t.Context(),
		"another plugin": vaultdomain.WithCaller(t.Context(), otherPlugin),
		"a longer id":    vaultdomain.WithCaller(t.Context(), syncPlugin+".x"),
		"another case":   vaultdomain.WithCaller(t.Context(), "MD.NUMEN.TOOLS.SYNC"),
	} {
		if err := vaultdomain.CheckWrite(ctx, managed); !errors.Is(err, vaultdomain.ErrReadOnly) {
			t.Errorf("%s: error = %v, want ErrReadOnly", name, err)
		}
	}
}

func TestErrReadOnly_ReadsAsTheTextOfTheWindow(t *testing.T) {
	t.Parallel()
	if got := vaultdomain.ErrReadOnly.Error(); got != "this vault is read only" {
		t.Errorf("text = %q", got)
	}
}
