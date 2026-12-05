package container

import (
	"context"

	windowlicense "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/license"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	licensingadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/licensing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/license"
)

func openLicenseUseCases(install pluginInstall, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *windowlicense.UseCases {
	if install.Licenses == nil {
		return nil
	}
	adapter := licensingadapter.NewAdapter(func(ctx context.Context) {
		if err := install.Configuration.Refresh(ctx); err != nil {
			settingsDeps.HandleError(err)
		}
	})
	envelopes := license.NewEnvelopes(install.Keys.Store, licensingadapter.EnvelopeCodec{})
	deps := license.NewDeps(install.Licenses, envelopes, adapter, adapter, vaultDeps.Clock, adapter).WithErrorReporter(settingsDeps.HandleError)
	return &windowlicense.UseCases{List: license.NewList(deps), Activate: license.NewActivate(deps), Deactivate: license.NewDeactivate(deps), Watch: license.NewWatch(deps)}
}
