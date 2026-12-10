package cloud

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

// Relay carries the sealed messages of a device link or invitation.
type Relay struct {
	client *syncclient.LinkClient
}

// NewRelay returns the relay of the server at address.
func NewRelay(address string, httpClient *http.Client) *Relay {
	return &Relay{client: syncclient.NewLinkClient(address, httpClient)}
}

func (r *Relay) CreateChannel(ctx context.Context) (relay.Channel, error) {
	answer, err := r.client.CreateChannel(ctx)
	return relay.Channel{ID: answer.ID, ExpiresAt: answer.ExpiresAt}, getRelayError(err)
}

func (r *Relay) SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error) {
	sequence, err := r.client.SendMessage(ctx, channelID, syncclient.LinkSide(to), body)
	return sequence, getRelayError(err)
}

func (r *Relay) WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error) {
	answer, err := r.client.WaitMessages(ctx, channelID, syncclient.LinkSide(reader), afterSeq, wait)
	if err != nil {
		return relay.Messages{}, getRelayError(err)
	}
	messages := make([]relay.Message, len(answer.Messages))
	for i, item := range answer.Messages {
		messages[i] = relay.Message{Seq: item.Seq, Body: item.Body}
	}
	return relay.Messages{Messages: messages, IsClosed: answer.IsClosed}, nil
}

func (r *Relay) CloseChannel(ctx context.Context, channelID []byte) error {
	return getRelayError(r.client.CloseChannel(ctx, channelID))
}

func getRelayError(err error) error {
	if limited, isLimited := errors.AsType[syncprotocol.RateLimitedError](err); isLimited {
		return session.RateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	switch {
	case errors.Is(err, syncprotocol.ErrChannelGone):
		return classifiedError{error: err, kind: relay.ErrChannelGone}
	case errors.Is(err, syncprotocol.ErrLinkBusy):
		return classifiedError{error: err, kind: relay.ErrLinkBusy}
	default:
		return classifyError(err)
	}
}

// IsSameAddress compares the normalized addresses of two sync servers.
func IsSameAddress(a, b string) bool { return syncprotocol.IsSameAddress(a, b) }

// IsUnreachable reports whether the transport could not reach the sync server.
func IsUnreachable(err error) bool {
	return errors.Is(err, session.ErrUnreachable) || errors.Is(err, syncprotocol.ErrUnreachable)
}
