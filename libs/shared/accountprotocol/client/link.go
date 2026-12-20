package client

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// LinkSide is one of the two devices of a link.
type LinkSide uint8

const (
	// LinkSideDisplayer is the device that shows the QR code.
	LinkSideDisplayer LinkSide = 1
	// LinkSideScanner is the device that reads it.
	LinkSideScanner LinkSide = 2
)

// LinkChannel is a channel of the relay.
type LinkChannel struct {
	ID        []byte
	ExpiresAt time.Time
}

// LinkMessage is a sealed message of the relay, numbered in the order it was posted.
type LinkMessage struct {
	Seq  uint32
	Body []byte
}

// LinkMessages is the answer of a wait: the messages, and whether the channel ended.
type LinkMessages struct {
	Messages []LinkMessage
	IsClosed bool
}

// LinkClient calls the link relay of one server. The relay needs no session.
type LinkClient struct {
	rpc accountv1connect.LinkServiceClient
}

// NewLinkClient returns the client of the relay of the server at address.
func NewLinkClient(address string, httpClient *http.Client) *LinkClient {
	options := connect.WithInterceptors(accountprotocol.NewVersionInterceptor())
	return &LinkClient{rpc: accountv1connect.NewLinkServiceClient(httpClient, address, options)}
}

// CreateChannel makes a channel that lives ten minutes.
func (c *LinkClient) CreateChannel(ctx context.Context) (LinkChannel, error) {
	response, err := c.rpc.CreateChannel(ctx, connect.NewRequest(&accountv1.CreateChannelRequest{}))
	if err != nil {
		return LinkChannel{}, readLinkError(err)
	}
	return LinkChannel{ID: response.Msg.GetChannelId(), ExpiresAt: time.Unix(response.Msg.GetExpiresAt(), 0)}, nil
}

// SendMessage stores a message for the side and returns its number. A channel that is not there is ErrChannelGone.
func (c *LinkClient) SendMessage(ctx context.Context, channelID []byte, to LinkSide, body []byte) (uint32, error) {
	response, err := c.rpc.SendMessage(ctx, connect.NewRequest(&accountv1.SendMessageRequest{
		ChannelId: channelID, To: writeLinkSide(to), Body: body,
	}))
	if err != nil {
		return 0, readLinkError(err)
	}
	return response.Msg.GetSeq(), nil
}

// WaitMessages returns the messages for the reader after afterSeq, waiting up to wait, at most 20 seconds, for one.
// A second wait on the same side is ErrLinkBusy.
func (c *LinkClient) WaitMessages(ctx context.Context, channelID []byte, reader LinkSide, afterSeq uint32, wait time.Duration) (LinkMessages, error) {
	response, err := c.rpc.WaitMessages(ctx, connect.NewRequest(&accountv1.WaitMessagesRequest{
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="a wait under a second is cut to 0 seconds, so a floor of -1ns, 0 or 1ns sends the same seconds"
		ChannelId: channelID, Reader: writeLinkSide(reader), AfterSeq: afterSeq, WaitSeconds: checkedint.ClampUint32(int(max(wait, 0) / time.Second)),
	}))
	if err != nil {
		return LinkMessages{}, readLinkError(err)
	}
	messages := make([]LinkMessage, 0, len(response.Msg.GetMessages()))
	for _, message := range response.Msg.GetMessages() {
		messages = append(messages, LinkMessage{Seq: message.GetSeq(), Body: message.GetBody()})
	}
	return LinkMessages{Messages: messages, IsClosed: response.Msg.GetIsClosed()}, nil
}

// CloseChannel ends the channel at once.
func (c *LinkClient) CloseChannel(ctx context.Context, channelID []byte) error {
	if _, err := c.rpc.CloseChannel(ctx, connect.NewRequest(&accountv1.CloseChannelRequest{ChannelId: channelID})); err != nil {
		return readLinkError(err)
	}
	return nil
}

func writeLinkSide(side LinkSide) accountv1.LinkSide {
	if side == LinkSideDisplayer {
		return accountv1.LinkSide_LINK_SIDE_DISPLAYER
	}
	if side == LinkSideScanner {
		return accountv1.LinkSide_LINK_SIDE_SCANNER
	}
	// gomutants:disable-next-line RETURN_ZERO reason="LINK_SIDE_UNSPECIFIED is the zero value of LinkSide"
	return accountv1.LinkSide_LINK_SIDE_UNSPECIFIED
}

func readLinkError(err error) error {
	failure, ok := errors.AsType[*connect.Error](err)
	// gomutants:disable-next-line BRANCH_IF reason="the Connect client returns every failure of a call as *connect.Error, so the branch never runs"
	if !ok {
		return accountprotocol.ReadError(err)
	}
	switch failure.Code() {
	case connect.CodeNotFound:
		return accountprotocol.NewLinkRefusal(accountprotocol.ErrChannelGone, failure)
	case connect.CodeAborted:
		return accountprotocol.NewLinkRefusal(accountprotocol.ErrLinkBusy, failure)
	case connect.CodeResourceExhausted:
		if limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](accountprotocol.ReadError(err)); isLimited {
			return accountprotocol.NewLinkRefusal(accountprotocol.ErrRateLimited, limited)
		}
		return accountprotocol.NewLinkRefusal(accountprotocol.ErrRateLimited, failure)
	default:
		return accountprotocol.ReadError(err)
	}
}
