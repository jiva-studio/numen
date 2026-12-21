package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type relayStub struct {
	accountv1connect.UnimplementedLinkServiceHandler

	mu        sync.Mutex
	fail      error
	seq       uint32
	queued    []*accountv1.LinkMessage
	closed    bool
	sentTo    []accountv1.LinkSide
	readers   []accountv1.LinkSide
	waits     []uint32
	closedIDs [][]byte
}

func (s *relayStub) SendMessage(_ context.Context, req *connect.Request[accountv1.SendMessageRequest]) (*connect.Response[accountv1.SendMessageResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	s.sentTo = append(s.sentTo, req.Msg.GetTo())
	s.seq++
	return connect.NewResponse(&accountv1.SendMessageResponse{Seq: s.seq}), nil
}

func (s *relayStub) WaitMessages(_ context.Context, req *connect.Request[accountv1.WaitMessagesRequest]) (*connect.Response[accountv1.WaitMessagesResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	s.readers = append(s.readers, req.Msg.GetReader())
	s.waits = append(s.waits, req.Msg.GetWaitSeconds())
	return connect.NewResponse(&accountv1.WaitMessagesResponse{Messages: s.queued, IsClosed: s.closed}), nil
}

func (s *relayStub) CreateChannel(context.Context, *connect.Request[accountv1.CreateChannelRequest]) (*connect.Response[accountv1.CreateChannelResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	return connect.NewResponse(&accountv1.CreateChannelResponse{ChannelId: []byte("channel-of-link1"), ExpiresAt: 1_800_000_600}), nil
}

func (s *relayStub) CloseChannel(_ context.Context, req *connect.Request[accountv1.CloseChannelRequest]) (*connect.Response[accountv1.CloseChannelResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail != nil {
		return nil, s.fail
	}
	s.closedIDs = append(s.closedIDs, req.Msg.GetChannelId())
	return connect.NewResponse(&accountv1.CloseChannelResponse{}), nil
}

func serveRelayStub(t *testing.T) (*relayStub, *accountclient.LinkClient) {
	t.Helper()
	stub := &relayStub{}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewLinkServiceHandler(stub))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return stub, accountclient.NewLinkClient(server.URL, http.DefaultClient)
}

func TestSendMessageNamesTheSideItIsFor(t *testing.T) {
	t.Parallel()
	stub, relay := serveRelayStub(t)
	channel := make([]byte, 16)

	for _, side := range []accountclient.LinkSide{accountclient.LinkSideDisplayer, accountclient.LinkSideScanner, accountclient.LinkSide(0), accountclient.LinkSide(3)} {
		if _, err := relay.SendMessage(t.Context(), channel, side, []byte("sealed offer")); err != nil {
			t.Fatal(err)
		}
	}

	want := []accountv1.LinkSide{accountv1.LinkSide_LINK_SIDE_DISPLAYER, accountv1.LinkSide_LINK_SIDE_SCANNER, accountv1.LinkSide_LINK_SIDE_UNSPECIFIED, accountv1.LinkSide_LINK_SIDE_UNSPECIFIED}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.sentTo) != len(want) {
		t.Fatalf("the relay got %v, want %v", stub.sentTo, want)
	}
	for index := range want {
		if stub.sentTo[index] != want[index] {
			t.Errorf("message %d went to %v, want %v", index, stub.sentTo[index], want[index])
		}
	}
}

func TestWaitMessagesSendsTheReaderAndTheWaitInSeconds(t *testing.T) {
	t.Parallel()
	stub, relay := serveRelayStub(t)

	if _, err := relay.WaitMessages(t.Context(), make([]byte, 16), accountclient.LinkSideScanner, 0, 2*time.Second); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.waits) != 1 || stub.waits[0] != 2 || stub.readers[0] != accountv1.LinkSide_LINK_SIDE_SCANNER {
		t.Errorf("the relay got the readers %v and the waits %v, want the scanner for 2 seconds", stub.readers, stub.waits)
	}
}

func TestSendMessageReturnsTheNumberOfTheMessage(t *testing.T) {
	t.Parallel()
	_, relay := serveRelayStub(t)
	channel := make([]byte, 16)

	first, err := relay.SendMessage(t.Context(), channel, accountclient.LinkSideScanner, []byte("sealed offer"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := relay.SendMessage(t.Context(), channel, accountclient.LinkSideScanner, []byte("sealed answer"))
	if err != nil {
		t.Fatal(err)
	}

	if first != 1 || second != 2 {
		t.Errorf("the messages got the numbers %d and %d, want 1 and 2", first, second)
	}
}

func TestWaitMessagesReturnsTheMessagesAndWhetherTheChannelEnded(t *testing.T) {
	t.Parallel()
	stub, relay := serveRelayStub(t)
	stub.queued = []*accountv1.LinkMessage{{Seq: 1, Body: []byte("sealed offer")}, {Seq: 2, Body: []byte("sealed answer")}}
	stub.closed = true

	got, err := relay.WaitMessages(t.Context(), make([]byte, 16), accountclient.LinkSideDisplayer, 0, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	want := accountclient.LinkMessages{Messages: []accountclient.LinkMessage{{Seq: 1, Body: []byte("sealed offer")}, {Seq: 2, Body: []byte("sealed answer")}}, IsClosed: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("WaitMessages = %+v, want %+v", got, want)
	}
}

func TestLinkClient_ReadsAClosedChannelAndABusyWait(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		code connect.Code
		want error
	}{
		"a gone channel": {code: connect.CodeNotFound, want: accountprotocol.ErrChannelGone},
		"a busy wait":    {code: connect.CodeAborted, want: accountprotocol.ErrLinkBusy},
	} {
		stub, relay := serveRelayStub(t)
		stub.fail = connect.NewError(one.code, errors.New("the relay does not take the message"))

		seq, sendErr := relay.SendMessage(t.Context(), make([]byte, 16), accountclient.LinkSideScanner, []byte("sealed offer"))
		_, waitErr := relay.WaitMessages(t.Context(), make([]byte, 16), accountclient.LinkSideScanner, 0, time.Second)

		if !errors.Is(sendErr, one.want) || !errors.Is(waitErr, one.want) {
			t.Errorf("%s: SendMessage = %v, WaitMessages = %v, want %v", name, sendErr, waitErr, one.want)
		}
		if seq != 0 {
			t.Errorf("%s: a failed message got the number %d, want none", name, seq)
		}
	}
}

func TestCreateChannelReturnsTheChannelAndItsExpiry(t *testing.T) {
	t.Parallel()
	_, relay := serveRelayStub(t)

	channel, err := relay.CreateChannel(t.Context())

	if err != nil || string(channel.ID) != "channel-of-link1" || !channel.ExpiresAt.Equal(time.Unix(1_800_000_600, 0)) {
		t.Errorf("CreateChannel = %+v, %v, want the channel of the relay and its expiry", channel, err)
	}
}

func TestCloseChannelEndsTheChannelItNames(t *testing.T) {
	t.Parallel()
	stub, relay := serveRelayStub(t)

	if err := relay.CloseChannel(t.Context(), []byte("channel-of-link1")); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.closedIDs) != 1 || string(stub.closedIDs[0]) != "channel-of-link1" {
		t.Errorf("the relay closed %q, want the channel of the link", stub.closedIDs)
	}
}

func TestLinkClient_MapsTheErrorsOfCreateAndCloseChannel(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		code connect.Code
		want error
	}{
		"a gone channel":         {code: connect.CodeNotFound, want: accountprotocol.ErrChannelGone},
		"a limit without a wait": {code: connect.CodeResourceExhausted, want: accountprotocol.ErrRateLimited},
		"a refused caller":       {code: connect.CodeUnauthenticated, want: accountprotocol.ErrUnauthenticated},
	} {
		stub, relay := serveRelayStub(t)
		stub.fail = connect.NewError(one.code, errors.New("the relay refuses the call"))

		channel, createErr := relay.CreateChannel(t.Context())
		closeErr := relay.CloseChannel(t.Context(), []byte("channel-of-link1"))

		if !errors.Is(createErr, one.want) || !errors.Is(closeErr, one.want) || connect.CodeOf(closeErr) != one.code {
			t.Errorf("%s: CreateChannel = %v, CloseChannel = %v, want %v", name, createErr, closeErr, one.want)
		}
		if channel.ID != nil {
			t.Errorf("%s: a refused channel is %q, want none", name, channel.ID)
		}
	}
}
