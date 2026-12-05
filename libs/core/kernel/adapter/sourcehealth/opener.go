// Package sourcehealth reports the health of the search source of the installation from the moment it is opened.
package sourcehealth

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
)

// Source is a search source that names its plugin and reports the outcome of each read of its description.
type Source interface {
	comparable
	PluginID() string
	WatchReadError(fn func(error))
}

// Opener opens the search source and has the health of its plugin follow every read of its description.
type Opener[S Source] struct {
	open   func(ctx context.Context, isWatching bool) (S, func() error, error)
	follow *pluginhealth.FollowSearchSource
}

// NewOpener returns the opener over open, which opens the source, and follow, which reports its reads.
func NewOpener[S Source](
	open func(ctx context.Context, isWatching bool) (S, func() error, error), follow *pluginhealth.FollowSearchSource,
) Opener[S] {
	return Opener[S]{open: open, follow: follow}
}

// OpenSource opens the source and reports every read of its description from now on. A source that is not
// opened reports nothing.
func (o Opener[S]) OpenSource(ctx context.Context, isWatching bool) (S, func() error, error) {
	source, closeSource, err := o.open(ctx, isWatching)
	var none S
	if source != none {
		o.follow.Execute(source)
	}
	return source, closeSource, err
}
