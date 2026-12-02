package settings

// ChangeSource calls the listeners it was given each time the connections it holds changed.
type ChangeSource interface {
	WatchChange(fn func())
}

// DetectionSource lets the settings feed follow the detected connections.
type DetectionSource interface {
	Follow(handleChange func(), report func(error))
}

// RefreshOnChange tells the readers of the settings when the connections change: after a write of the
// connections, and after a provider reported other detected connections.
type RefreshOnChange struct {
	publish *PublishSettingChanges
	report  func(error)
}

// NewRefreshOnChange returns the use case over the feed. report receives the failures of a provider and of
// the file the answers are kept in.
func NewRefreshOnChange(publish *PublishSettingChanges, report func(error)) *RefreshOnChange {
	return &RefreshOnChange{publish: publish, report: report}
}

// FollowWrites refreshes the feed after each write of the connections of the source.
func (u *RefreshOnChange) FollowWrites(source ChangeSource) { source.WatchChange(u.publish.Refresh) }

// FollowDetection refreshes the feed each time the detected connections changed.
func (u *RefreshOnChange) FollowDetection(source DetectionSource) {
	source.Follow(u.publish.Refresh, u.report)
}
