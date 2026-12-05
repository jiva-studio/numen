package windowwiring

// Profile is what a window is made of beyond the parts every window has: the plugin vault with its
// endpoints and the text versions of the notes.
type Profile struct {
	HasPluginVault  bool
	HasTextVersions bool
}

func GetEditorProfile() Profile {
	return Profile{HasPluginVault: true, HasTextVersions: true}
}

func GetFlashcardsProfile() Profile {
	return Profile{}
}
