package connections_test

import (
	"net"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/connections"
)

func TestCloseWithoutCallClosesTheOpenConnectionsAndTheOnesOpenedLater(t *testing.T) {
	t.Parallel()
	tracker := connections.NewTracker()
	open, later, serving := &recordedConnection{}, &recordedConnection{}, &recordedConnection{}
	tracker.Track(open, http.StateNew)
	tracker.Track(serving, http.StateNew)
	tracker.StartCall(tracker.AddToContext(t.Context(), serving))

	tracker.CloseWithoutCall()
	tracker.Track(later, http.StateNew)

	if !open.isClosed {
		t.Error("the connection without a call is open")
	}
	if !later.isClosed {
		t.Error("the connection opened after the close is open")
	}
	if serving.isClosed {
		t.Error("the connection that serves a call is closed")
	}
}

func TestAConnectionServesNoCallOnceItsAnswerIsSent(t *testing.T) {
	t.Parallel()
	tracker := connections.NewTracker()
	conn := &recordedConnection{}
	tracker.Track(conn, http.StateNew)
	tracker.StartCall(tracker.AddToContext(t.Context(), conn))
	tracker.Track(conn, http.StateIdle)

	tracker.CloseWithoutCall()

	if !conn.isClosed {
		t.Error("the connection whose call has ended is open")
	}
}

type recordedConnection struct {
	net.Conn
	isClosed bool
}

func (c *recordedConnection) Close() error {
	c.isClosed = true
	return nil
}
