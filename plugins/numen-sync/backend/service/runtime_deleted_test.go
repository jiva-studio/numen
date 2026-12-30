package service

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/deletedaccount"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

func TestRuntime_ADeviceThatWasClosedDuringTheDeletionOpensNoAccountUntilThePersonChoosesAgain(t *testing.T) {
	remote := signintest.NewServer(t, clock.System{}.Now, func(key, message, signature []byte) bool {
		return len(signature) == 64 && identity.VerifyForPlugin(key, accountprotocol.SignInPluginID, message, [64]byte(signature))
	}, "session")
	settings := map[string]string{settingswire.SettingServer: remote.URL, settingswire.SettingSignInServer: remote.URL}
	phone := newComputer(t)
	first, backend := phone.startWith(t, settings)
	logError(t, getError(backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})))
	choices := choicefile.New(cache.GetDataDir).GetChoices(remote.URL)
	waitUntil(t, "the record of the first sign-in of the phone", func() bool {
		isNew, err := choices.IsNewChoice(t.Context(), phone.identity.Public().AccountFingerprint)
		return err == nil && !isNew && remote.CountSignIns() > 0
	})
	first.stop()
	remote.DeleteAccount()
	signIns := remote.CountSignIns()

	_, backend = phone.startWith(t, settings)
	waitUntil(t, "the notice that the account was deleted", func() bool {
		return slices.ContainsFunc(phone.health.List(), func(item health.Item) bool { return item.Key == deletedaccount.ItemKey })
	})
	waitUntil(t, "the end of the choice", func() bool {
		status, err := backend.Vaults.GetStatus(t.Context(), api.GetStatusRequest{})
		return err == nil && !status.IsSyncChosen
	})

	if remote.CountReopenings() != 0 || remote.CountSignIns() != signIns {
		t.Fatalf("the phone opened the account again %d times with %d new sign-ins, want none by itself", remote.CountReopenings(), remote.CountSignIns()-signIns)
	}
	logError(t, getError(backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})))
	waitUntil(t, "the sign-in after the choice", func() bool { return remote.CountReopenings() == 1 })
}
