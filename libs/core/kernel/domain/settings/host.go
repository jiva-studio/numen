package settings

// HostSettings is what the settings file gives the plugin host: the settings of each plugin, the
// performance profile, the compute device the plugins run on, and the notices reading the file raised.
type HostSettings struct {
	Plugins map[string]map[string]any
	Profile string
	Device  string
	Notices []string
}
