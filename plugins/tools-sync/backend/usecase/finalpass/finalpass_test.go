package finalpass_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
)

type canceledPass struct{}

func (canceledPass) Execute(context.Context, domain.VaultID) error {
	return fmt.Errorf("pass: %w", ports.ErrPassCanceled)
}

func TestFinalPass_ShowsNoFailureForAPassThatAStopOfTheVaultCanceled(t *testing.T) {
	t.Parallel()
	vault := hosttest.CreateOnDisk(t, "notes", nil)
	host := synctest.Host{Root: vault}
	links := hoststore.NewLinks(hoststore.New(host))
	if err := links.WriteLink(t.Context(), vault.Vault().ID, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	uc := finalpass.NewFinalPass(finalpass.Deps{
		Pass: canceledPass{}, Host: host, State: links, Clock: clock.System{}, IsUnreachable: func(error) bool { return false },
	})

	if err := uc.Execute(t.Context()); err != nil {
		t.Errorf("Execute() = %v, want no failure for a canceled pass", err)
	}
}
