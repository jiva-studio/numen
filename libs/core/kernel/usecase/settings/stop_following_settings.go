package settings

// StopFollowingSettings ends the delivery of setting changes to one plugin host, and with the last reader the watch
// of the settings file.
type StopFollowingSettings struct {
	hosts *HostSubscriptions
	host  *HostKey
}

// NewStopFollowingSettings returns the use case for the host of hosts that host names.
func NewStopFollowingSettings(hosts *HostSubscriptions, host *HostKey) *StopFollowingSettings {
	return &StopFollowingSettings{hosts: hosts, host: host}
}

// Execute returns after a change being delivered to the host has ended. A host that follows no changes is left as it
// is.
func (u *StopFollowingSettings) Execute() {
	u.hosts.Unsubscribe(u.host)
}
