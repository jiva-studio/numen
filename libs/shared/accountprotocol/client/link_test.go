package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type relayStub struct {
	accountv1connect.UnimplementedLinkServiceHandler

	mu      sync.Mutex
	sentTo  []accountv1.LinkSide
	readers []accountv1.LinkSide
	waits   []uint32
}

func (s *relayStub) SendMessage(_ context.Context, req *connect.Request[accountv1.SendMessageRequest]) (*connect.Response[accountv1.SendMessageResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sentTo = append(s.sentTo, req.Msg.GetTo())
	return connect.NewResponse(&accountv1.SendMessageResponse{Seq: uint32(len(s.sentTo))}), nil
}

func (s *relayStub) WaitMessages(_ context.Context, req *connect.Request[accountv1.WaitMessagesRequest]) (*connect.Response[accountv1.WaitMessagesResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readers = append(s.readers, req.Msg.GetReader())
	s.waits = append(s.waits, req.Msg.GetWaitSeconds())
	return connect.NewResponse(&accountv1.WaitMessagesResponse{}), nil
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
