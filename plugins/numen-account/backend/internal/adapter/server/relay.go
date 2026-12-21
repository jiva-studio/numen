package server

import (
	"context"
	"time"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
)

// Relay carries the sealed messages of a device link. It needs no session.
type Relay struct{ server *Server }

// NewRelay reads the address of server at each call, so a changed setting reaches the next call.
func NewRelay(server *Server) *Relay { return &Relay{server: server} }

func (r *Relay) newClient() (*accountclient.LinkClient, error) {
	address, err := r.server.getAddress()
	if err != nil {
		return nil, err
	}
	return accountclient.NewLinkClient(address, r.server.getRPC()), nil
}

// CreateChannel makes a channel that lives ten minutes.
func (r *Relay) CreateChannel(ctx context.Context) (relay.Channel, error) {
	client, err := r.newClient()
	if err != nil {
		return relay.Channel{}, err
	}
	answer, err := client.CreateChannel(ctx)
	return relay.Channel{ID: answer.ID, ExpiresAt: answer.ExpiresAt}, readError(err)
}

// SendMessage posts a sealed message for the other side and returns its number.
func (r *Relay) SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error) {
	client, err := r.newClient()
	if err != nil {
		return 0, err
	}
	sequence, err := client.SendMessage(ctx, channelID, accountclient.LinkSide(to), body)
	return sequence, readError(err)
}

// WaitMessages returns at the first message after afterSeq for reader, or empty once wait passes.
func (r *Relay) WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error) {
	client, err := r.newClient()
	if err != nil {
		return relay.Messages{}, err
	}
	answer, err := client.WaitMessages(ctx, channelID, accountclient.LinkSide(reader), afterSeq, wait)
	if err != nil {
		return relay.Messages{}, readError(err)
	}
	messages := make([]relay.Message, len(answer.Messages))
	for i, item := range answer.Messages {
		messages[i] = relay.Message{Seq: item.Seq, Body: item.Body}
	}
	return relay.Messages{Messages: messages, IsClosed: answer.IsClosed}, nil
}

// CloseChannel ends the channel.
func (r *Relay) CloseChannel(ctx context.Context, channelID []byte) error {
	client, err := r.newClient()
	if err != nil {
		return err
	}
	return readError(client.CloseChannel(ctx, channelID))
}
