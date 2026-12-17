package pluginhealth

// ReadErrorSource is a search source that reports the outcome of each read of its description. WatchReadError
// passes fn the outcome of the last read at once, and then every outcome that follows.
type ReadErrorSource interface {
	PluginID() string
	WatchReadError(fn func(error))
}

// FollowSearchSource lists the plugins left unchosen as the search source and the failed reads of the description of
// the opened source, and removes the item of a read that succeeds.
type FollowSearchSource struct {
	report   *ReportSearchSource
	unchosen *ReportUnchosenSearchSources
}

// NewFollowSearchSource returns the use case over the report of the reads and the report of the unchosen plugins.
func NewFollowSearchSource(report *ReportSearchSource, unchosen *ReportUnchosenSearchSources) *FollowSearchSource {
	return &FollowSearchSource{report: report, unchosen: unchosen}
}

// Execute reports the plugins of unchosen, and every read of source from now on. A nil source is none opened.
func (u *FollowSearchSource) Execute(unchosen []string, source ReadErrorSource) {
	u.unchosen.Execute(unchosen)
	if source == nil {
		return
	}
	pluginID := source.PluginID()
	source.WatchReadError(func(err error) { u.report.Execute(pluginID, err) })
}
