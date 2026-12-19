package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func openPluginAccount(res *Resources, management *PluginManagement, supervision *PluginSupervision) *identity.PublishPresence {
	supervision.account = openAccount(res)
	supervision.accountLink = openAccountLink(res, supervision.account, management.Registry)
	presence := identity.NewPublishPresence(management.Requirements, management.Keeper, supervision.account, res.links)
	supervision.presence = presence
	return presence
}
