package settings

// HostSettings is what the settings file gives the plugin host: the settings of each plugin, the
// performance profile, the compute device the plugins run on, the providers the person chose and the notices reading the file raised.
type HostSettings struct {
	Plugins   map[string]map[string]any
	Profile   string
	Device    string
	Providers ProviderSettings
	Notices   []Notice
}
