package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func requireAccount(management *PluginManagement, account *identity.Account) {
	identity.NewPublishPresence(account, management.Requirements, management.Keeper).Follow(context.Background())
}
