package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func createSourceRemoval(lender *hostendpoint.Lender) *pluginindex.Removal {
	return pluginindex.NewRemoval(func() (*pluginindex.PluginSources, []domain.Vault, error) {
		lent := lender.Get()
		if lent.Collections.Sources == nil || lent.Vault == nil {
			return nil, nil, nil
		}
		vaults, err := lent.Vault.Switch.GetVaults()
		return lent.Collections.Sources, vaults, err
	})
}
