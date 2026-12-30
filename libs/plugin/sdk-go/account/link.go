package account

import (
	"context"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// LinkWork is what the courier of a link carries between the core of this device and the relay.
//
//numen:api
type LinkWork struct {
	// Version changes at each change of the link; pass it back to acknowledge the blobs it covers.
	Version uint64
	// IsActive is false when no link is in progress.
	IsActive bool
	// WantsChannel is true when the device that shows the QR code waits for a channel id from the relay.
	WantsChannel bool
	// ChannelID is the channel of the link, 16 bytes, once known.
	ChannelID []byte
	// Server is the origin the QR code names, empty for the default server.
	Server string
	// Outbound holds the blobs to post to the other side, in order.
	Outbound [][]byte
	// IsClosed is true when the link ended: close the channel.
	IsClosed bool
	// IsJoined is true when this device joined the account by the link once the person confirmed it.
	IsJoined bool
}

// ChainPublish is a chain the server must hold before the core goes on.
//
//numen:api
type ChainPublish struct {
	// IsPending is false when the core waits for no chain.
	IsPending bool
	// Chain is the chain to append to the account chain of the server.
	Chain []byte
	// IsReady is true when the chain may go to the server: always for a link, and for a revoke once every enabled plugin with the
	// permission identity:revoke answered it.
	IsReady bool
	// IsBounded is true for a revoke a plugin answered with the boundaries of the logs it keeps.
	IsBounded bool
	// RevokedDevice is the signing key of the device the pending revoke removes, empty for a link.
	RevokedDevice []byte
	// IsAnswerDue is true when this plugin has the permission identity:revoke and has not answered the pending revoke, or declined it.
	IsAnswerDue bool
	// Progress is how far the pending revoke went at the server, as PutRevokeProgress last told the core; 0 for none.
	Progress RevokeProgress
	// StaleChainLength is the length of a longer chain the server holds, from PutChainStale until a chain is adopted; 0 for none.
	StaleChainLength uint32
}

// RevokeProgress is how the revoke of a device goes at the server.
//
//numen:api
type RevokeProgress int

const (
	// RevokeSignedOut means the server ended the sessions of the device.
	RevokeSignedOut RevokeProgress = iota + 1
	// RevokeHeld means the server holds log entries of the device that no plugin on this device bounded.
	RevokeHeld
	// RevokeBoundaryStale means the server found a log past a boundary of the revoke; the core asks for the answers again.
	RevokeBoundaryStale
	// RevokeFailed means the revoke cannot go out; the core ends it and lists the reason with the device.
	RevokeFailed
)

// GetLinkWork returns what the courier carries. Where the version differs from sinceVersion it answers at once, and else
// after wait, at most 20 seconds, or the next change. It drops the blobs the version sinceVersion covers.
func (c *Client) GetLinkWork(ctx context.Context, sinceVersion uint64, wait time.Duration) (LinkWork, error) {
	response, err := c.rpc.GetLinkWork(ctx, connect.NewRequest(&v1.GetLinkWorkRequest{
		SinceVersion: sinceVersion, WaitSeconds: checkedint.ClampUint32(int(max(wait, 0) / time.Second)),
	}))
	if err != nil {
		return LinkWork{}, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return LinkWork{}, err
	}
	return LinkWork{
		Version:      response.Msg.GetVersion(),
		IsActive:     response.Msg.GetIsActive(),
		WantsChannel: response.Msg.GetWantsChannel(),
		ChannelID:    response.Msg.GetChannelId(),
		Server:       response.Msg.GetServer(),
		Outbound:     response.Msg.GetOutbound(),
		IsClosed:     response.Msg.GetIsClosed(),
		IsJoined:     response.Msg.GetIsJoined(),
	}, nil
}

// SetLinkChannel gives the link the channel of 16 bytes the relay made. It returns ErrNoLink where no link waits for one.
func (c *Client) SetLinkChannel(ctx context.Context, id []byte) error {
	response, err := c.rpc.SetLinkChannel(ctx, connect.NewRequest(&v1.SetLinkChannelRequest{ChannelId: id}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// PutLinkInbound hands the core a blob the other side posted. It returns ErrNoLink where no link is in progress.
func (c *Client) PutLinkInbound(ctx context.Context, blob []byte) error {
	response, err := c.rpc.PutLinkInbound(ctx, connect.NewRequest(&v1.PutLinkInboundRequest{Blob: blob}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// GetChainPublish returns the chain the core waits to have accepted by the server.
func (c *Client) GetChainPublish(ctx context.Context) (ChainPublish, error) {
	response, err := c.rpc.GetChainPublish(ctx, connect.NewRequest(&v1.GetChainPublishRequest{}))
	if err != nil {
		return ChainPublish{}, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return ChainPublish{}, err
	}
	return ChainPublish{
		IsPending:        response.Msg.GetIsPending(),
		Chain:            response.Msg.GetChain(),
		IsReady:          response.Msg.GetIsReady(),
		IsBounded:        response.Msg.GetIsBounded(),
		RevokedDevice:    response.Msg.GetRevokedDeviceSignKey(),
		IsAnswerDue:      response.Msg.GetIsAnswerDue(),
		Progress:         readRevokeProgress(response.Msg.GetRevokeProgress()),
		StaleChainLength: response.Msg.GetStaleChainLength(),
	}, nil
}

// PutChainPublished tells the core the answer of the server to the chain it published. Where another device appended
// first, accepted is false and latest is the chain the server holds. It returns ErrNoLink where nothing waited for the server.
func (c *Client) PutChainPublished(ctx context.Context, accepted bool, latest []byte) error {
	response, err := c.rpc.PutChainPublished(ctx, connect.NewRequest(&v1.PutChainPublishedRequest{Accepted: accepted, Latest: latest}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// AdoptChain gives the core a chain the server holds. It returns ErrInvalidChain for bytes that are not a chain or that
// do not extend the chain of this device. Either way it ends the wait PutChainStale started.
func (c *Client) AdoptChain(ctx context.Context, chain []byte) error {
	response, err := c.rpc.AdoptChain(ctx, connect.NewRequest(&v1.AdoptChainRequest{Chain: chain}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// LogPosition is an entry of a log a plugin keeps outside the chain.
//
//numen:api
type LogPosition struct {
	// Log is the id of the log, 1 to 32 bytes.
	Log []byte
	// Version is the version of the entry, 1 or more.
	Version uint64
	// Hash is the hash of the entry.
	Hash [32]byte
}

// PutRevokeBoundaries answers the pending revoke of the device with the head of each log this plugin keeps that holds an entry of the
// device. The core signs the boundaries of every answer into the revoke and returns the chain to publish. It needs the permission
// identity:revoke and returns ErrNoPendingRevoke where no revoke of the device is pending.
func (c *Client) PutRevokeBoundaries(ctx context.Context, device []byte, boundaries []LogPosition) ([]byte, error) {
	positions := make([]*v1.LogPosition, 0, len(boundaries))
	for _, boundary := range boundaries {
		positions = append(positions, &v1.LogPosition{Log: boundary.Log, Version: boundary.Version, Hash: boundary.Hash[:]})
	}
	return answerRevoke(ctx, c.rpc, &v1.PutRevokeBoundariesRequest{DeviceSignKey: device, Boundaries: positions})
}

// DeclineRevoke answers the pending revoke of the device that this plugin keeps no logs of the account on this device, so its answer
// bounds nothing. It needs the permission identity:revoke and returns ErrNoPendingRevoke where no revoke of the device is pending.
func (c *Client) DeclineRevoke(ctx context.Context, device []byte) ([]byte, error) {
	return answerRevoke(ctx, c.rpc, &v1.PutRevokeBoundariesRequest{DeviceSignKey: device, IsDeclined: true})
}

func answerRevoke(ctx context.Context, rpc numenv1connect.HostAccountServiceClient, answer *v1.PutRevokeBoundariesRequest) ([]byte, error) {
	response, err := rpc.PutRevokeBoundaries(ctx, connect.NewRequest(answer))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetChain(), nil
}

// PutRevokeProgress tells the core how the pending revoke of the device goes at the server. RevokeBoundaryStale makes the core ask the
// plugins that keep logs to answer again; RevokeFailed ends the revoke and lists detail, the reason shown to the person (at most 500
// characters), with the device. It returns ErrNoPendingRevoke where no revoke of the device is pending.
func (c *Client) PutRevokeProgress(ctx context.Context, device []byte, progress RevokeProgress, detail string) error {
	response, err := c.rpc.PutRevokeProgress(ctx, connect.NewRequest(&v1.PutRevokeProgressRequest{
		DeviceSignKey: device, Progress: getRevokeProgressCode(progress), Detail: detail,
	}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// PutChainStale tells the core that the server holds a chain of the account of the length, longer than the chain of this device. The
// core keeps the plugins that adopt chains running and shows them the length until one adopts a chain.
func (c *Client) PutChainStale(ctx context.Context, length uint32) error {
	response, err := c.rpc.PutChainStale(ctx, connect.NewRequest(&v1.PutChainStaleRequest{ChainLength: length}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

func readRevokeProgress(progress v1.RevokeProgress) RevokeProgress {
	switch progress {
	case v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED:
		return 0
	case v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT:
		return RevokeSignedOut
	case v1.RevokeProgress_REVOKE_PROGRESS_HELD:
		return RevokeHeld
	case v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE:
		return RevokeBoundaryStale
	case v1.RevokeProgress_REVOKE_PROGRESS_FAILED:
		return RevokeFailed
	}
	return 0
}

func getRevokeProgressCode(progress RevokeProgress) v1.RevokeProgress {
	switch progress {
	case RevokeSignedOut:
		return v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT
	case RevokeHeld:
		return v1.RevokeProgress_REVOKE_PROGRESS_HELD
	case RevokeBoundaryStale:
		return v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE
	case RevokeFailed:
		return v1.RevokeProgress_REVOKE_PROGRESS_FAILED
	}
	return v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED
}
