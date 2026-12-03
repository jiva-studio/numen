package pluginhealth

// ReadErrorSource is a search source that reports the outcome of each read of its description. WatchReadError
// passes fn the outcome of the last read at once, and then every outcome that follows.
type ReadErrorSource interface {
	PluginID() string
	WatchReadError(fn func(error))
}

// FollowSearchSource lists the failed reads of the description of a search source, and removes the item of a
// read that succeeds.
type FollowSearchSource struct{ report *ReportSearchSource }

// NewFollowSearchSource returns the use case over the report.
func NewFollowSearchSource(report *ReportSearchSource) *FollowSearchSource {
	return &FollowSearchSource{report: report}
}

// Execute reports every read of the source from now on.
func (u *FollowSearchSource) Execute(source ReadErrorSource) {
	pluginID := source.PluginID()
	source.WatchReadError(func(err error) { u.report.Execute(pluginID, err) })
}
