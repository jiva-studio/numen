package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

// OpenPluginAccount gives the plugin processes the account of the installation and the link calls over it, and
// returns the use case that publishes its presence to the plugins that require an identity.
func OpenPluginAccount(res *Resources, management *PluginManagement, supervision *PluginSupervision) *identity.PublishPresence {
	supervision.Account = openAccount(res)
	supervision.AccountLink = openAccountLink(res, supervision.Account)
	presence := identity.NewPublishPresence(management.Requirements, management.Keeper, supervision.Account, res.links)
	supervision.Presence = presence
	return presence
}
