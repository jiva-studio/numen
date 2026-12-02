package searchsourceport

// ReadReporter receives the outcome of every read of the description of the source of a plugin.
type ReadReporter interface {
	ReportRead(pluginID string, readErr error)
}

// DescriptionFollower keeps what depends on the description of a source up to date: watch subscribes the
// callback it receives to every change of the description.
type DescriptionFollower interface {
	Follow(source Source, watch func(func()))
}
