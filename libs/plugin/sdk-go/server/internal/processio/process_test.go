package processio

import (
	"errors"
	"net"
	"testing"
)

type failingCloseListener struct {
	net.Listener
	closeErr error
}

func (l failingCloseListener) Close() error {
	return errors.Join(l.Listener.Close(), l.closeErr)
}

func TestCloseListenerReturnsAFailureOtherThanAClosedListener(t *testing.T) {
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("close failed")
	p := &Process{listener: failingCloseListener{Listener: ln, closeErr: wantErr}}

	if err := p.CloseListener(); !errors.Is(err, wantErr) {
		t.Fatalf("CloseListener() = %v, want %v", err, wantErr)
	}
}
