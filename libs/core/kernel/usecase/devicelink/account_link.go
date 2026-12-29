package devicelink

import (
	"context"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// AccountLink is what a plugin with the identity permission may ask of the link in progress and of the chain the
// server holds.
type AccountLink struct{ deps Deps }

// NewAccountLink returns the link and chain calls over d.
func NewAccountLink(d Deps) *AccountLink { return &AccountLink{deps: d} }

// GetLinkWork returns what the courier of the link carries.
func (a *AccountLink) GetLinkWork(ctx context.Context, sinceVersion uint64, wait time.Duration) (identitydomain.LinkWork, error) {
	return NewGetLinkWork(a.deps).Execute(ctx, sinceVersion, wait)
}

// SetLinkChannel gives the link the channel the courier made.
func (a *AccountLink) SetLinkChannel(ctx context.Context, id []byte) error {
	return NewSetLinkChannel(a.deps).Execute(ctx, id)
}

// PutLinkInbound hands the core a blob of the other side.
func (a *AccountLink) PutLinkInbound(ctx context.Context, blob []byte) error {
	return NewPutLinkInbound(a.deps).Execute(ctx, blob)
}

// GetChainPublish returns the chain the server must hold before the core goes on, as the plugin pluginID sees it.
func (a *AccountLink) GetChainPublish(ctx context.Context, pluginID string) (identitydomain.ChainPublish, error) {
	return NewGetChainPublish(a.deps).Execute(ctx, pluginID)
}

// PutChainPublished tells the core the answer of the server to the chain the plugin pluginID published.
func (a *AccountLink) PutChainPublished(ctx context.Context, pluginID string, accepted bool, latest []byte) error {
	return NewPutChainPublished(a.deps).Execute(ctx, pluginID, accepted, latest)
}

// AdoptChain gives the core a chain the server holds.
func (a *AccountLink) AdoptChain(ctx context.Context, chain []byte) error {
	return NewAdoptChain(a.deps).Execute(ctx, chain)
}

// PutRevokeBoundaries keeps the answer of the plugin pluginID to the pending revoke of the device and returns the chain to publish.
func (a *AccountLink) PutRevokeBoundaries(
	ctx context.Context, pluginID string, device []byte, boundaries []identitylib.LogPosition, isDeclined bool,
) ([]byte, error) {
	return NewPutRevokeBoundaries(a.deps).Execute(ctx, pluginID, device, boundaries, isDeclined)
}

// PutRevokeProgress tells the core how the pending revoke of the device goes at the server.
func (a *AccountLink) PutRevokeProgress(ctx context.Context, device []byte, progress identitydomain.RevokeProgress, detail string) error {
	return NewPutRevokeProgress(a.deps).Execute(ctx, device, progress, detail)
}

// PutChainStale tells the core the length of a longer chain the server holds.
func (a *AccountLink) PutChainStale(ctx context.Context, length uint32) error {
	return NewPutChainStale(a.deps).Execute(ctx, length)
}
