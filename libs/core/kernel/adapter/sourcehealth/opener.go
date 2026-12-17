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

// Opener opens the search source the binding chooses, lists the plugins a person has to choose among, and has the
// health of the plugin it opens follow every read of its description.
type Opener[S Source] struct {
	binding  Binding[S]
	unchosen *pluginhealth.ReportUnchosenSearchSources
	follow   *pluginhealth.FollowSearchSource
}

// NewOpener returns the opener over the binding, the report of the plugins left unchosen and the report of the reads.
func NewOpener[S Source](
	binding Binding[S], unchosen *pluginhealth.ReportUnchosenSearchSources, follow *pluginhealth.FollowSearchSource,
) Opener[S] {
	return Opener[S]{binding: binding, unchosen: unchosen, follow: follow}
}

// OpenSource chooses the source, reports the plugins left unchosen, opens the chosen one and reports every read of
// its description from now on. A source that is not opened reports nothing.
func (o Opener[S]) OpenSource(ctx context.Context, isWatching bool) (S, func() error, error) {
	var none S
	choice, err := o.binding.ChooseSource()
	if err != nil {
		return none, func() error { return nil }, err
	}
	o.unchosen.Execute(choice.Unchosen)
	source, closeSource, err := o.binding.OpenSource(ctx, isWatching, choice.PluginID)
	if source != none {
		o.follow.Execute(source)
	}
	return source, closeSource, err
}
