package connection

// RefreshOnAnswer refreshes the listings kept for a connection each time a provider answered a call through it.
type RefreshOnAnswer struct{ options *Options }

// NewRefreshOnAnswer returns the use case over the options.
func NewRefreshOnAnswer(options *Options) *RefreshOnAnswer { return &RefreshOnAnswer{options: options} }

// HandleAnswer refreshes the listings of the connection that answered.
func (u *RefreshOnAnswer) HandleAnswer(connectionID string) { u.options.RefreshRunning(connectionID) }
