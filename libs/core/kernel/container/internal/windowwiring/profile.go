package windowwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
)

// Profile is what a window is made of beyond the parts every window has: the plugin vault with its
// endpoints and the text versions of the notes. HasNoTrash is a device without a trash that a person can open.
type Profile struct {
	HasPluginVault  bool
	HasTextVersions bool
	HasNoTrash      bool
}

func GetEditorProfile() Profile {
	return Profile{HasPluginVault: true, HasTextVersions: true}
}

func GetFlashcardsProfile() Profile {
	return Profile{}
}

func getTrash(profile Profile, clock vaultwiring.Clock) vault.Trash {
	if profile.HasNoTrash {
		return vaultwiring.CreateDeletion()
	}
	return vaultwiring.CreateTrash(clock)
}
