// Package sourcehealth reports the health of the search source of the installation from the moment it is chosen.
package sourcehealth

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
)

// Source is a search source that names its plugin and reports the outcome of each read of its description.
type Source interface {
	comparable
	PluginID() string
	WatchReadError(fn func(error))
}

// Binding chooses the plugin of the search source and opens a plugin as the source.
type Binding[S Source] interface {
	ChooseSource() (searchsource.Choice, error)
	OpenSource(ctx context.Context, isWatching bool, pluginID string) (S, func() error, error)
}

// Opener opens the search source the binding chooses and has the health of the plugins follow the choice and every
// read of the description of the source.
type Opener[S Source] struct {
	binding Binding[S]
	follow  *pluginhealth.FollowSearchSource
}

// NewOpener returns the opener over the binding and the use case that reports the health of the source.
func NewOpener[S Source](binding Binding[S], follow *pluginhealth.FollowSearchSource) Opener[S] {
	return Opener[S]{binding: binding, follow: follow}
}

// OpenSource chooses the source, opens the chosen one and reports the plugins left unchosen and every read of the
// description of the source from now on.
func (o Opener[S]) OpenSource(ctx context.Context, isWatching bool) (S, func() error, error) {
	var none S
	choice, err := o.binding.ChooseSource()
	if err != nil {
		return none, func() error { return nil }, err
	}
	source, closeSource, err := o.binding.OpenSource(ctx, isWatching, choice.PluginID)
	var opened pluginhealth.ReadErrorSource
	if source != none {
		opened = source
	}
	o.follow.Execute(choice.Unchosen, opened)
	return source, closeSource, err
}
