package identity

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// RequirementSink receives whether a condition of the host that a plugin manifest requires holds.
type RequirementSink interface {
	SetMet(requirement string, met bool)
}

// PluginRefresher matches the plugins that require a condition of the host to it.
type PluginRefresher interface {
	Refresh(ctx context.Context)
}

// PublishPresence tells the plugin runtime whether this device has an identity, now and at each change of it, so
// that a backend which requires the identity starts and stops with it.
type PublishPresence struct {
	account   *Account
	sink      RequirementSink
	refresher PluginRefresher
}

// NewPublishPresence returns the use case over the account.
func NewPublishPresence(account *Account, sink RequirementSink, refresher PluginRefresher) *PublishPresence {
	return &PublishPresence{account: account, sink: sink, refresher: refresher}
}

// Follow publishes the presence now, and again with a refresh of the plugins each time the account changes.
func (u *PublishPresence) Follow(ctx context.Context) {
	u.publish(ctx)
	u.account.OnChange(func() { u.Execute(context.WithoutCancel(ctx)) })
}

// Execute publishes the presence and refreshes the plugins that require it.
func (u *PublishPresence) Execute(ctx context.Context) {
	u.publish(ctx)
	u.refresher.Refresh(ctx)
}

func (u *PublishPresence) publish(ctx context.Context) {
	u.sink.SetMet(manifest.RequirementIdentity, u.account.IsPresent(ctx))
}
