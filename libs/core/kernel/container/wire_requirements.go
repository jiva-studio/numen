package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

// OpenPluginAccount gives the plugin processes the account of the installation and the link calls over it, and
// returns the use case that publishes its presence to the plugins that require an identity.
func OpenPluginAccount(res *Resources, management *PluginManagement, supervision *PluginSupervision) *identity.PublishPresence {
	supervision.account = openAccount(res)
	supervision.accountLink = openAccountLink(res, supervision.account)
	presence := identity.NewPublishPresence(management.roles.Requirements, management.roles.Keeper, supervision.account, res.links)
	supervision.presence = presence
	return presence
}
