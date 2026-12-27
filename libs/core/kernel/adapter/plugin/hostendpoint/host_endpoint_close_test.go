package hostendpoint

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// A client transport keeps a connection it dialed for a call that another connection served.
func TestCloseEndsAConnectionWithoutARequestAndLetsARunningCallEnd(t *testing.T) {
	t.Parallel()
	for name, sent := range map[string]string{
		"nothing sent":             "",
		"a part of a request sent": "POST /numen.v1.HostVaultService/OpenVault HTTP/1.1\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			list := newRecordingList()
			list.release = make(chan struct{})
			release := sync.OnceFunc(func() { close(list.release) })
			t.Cleanup(release)
			endpoint, client := openListEndpoint(t, list)
			conn := dialEndpoint(t, endpoint)
			if _, err := io.WriteString(conn, sent); err != nil {
				t.Fatal(err)
			}
			callResult := make(chan error, 1)
			go func() {
				_, err := client.OpenVault(context.WithoutCancel(t.Context()), connect.NewRequest(&v1.OpenVaultRequest{Id: "v2"}))
				callResult <- err
			}()
			select {
			case <-list.openCh:
			case err := <-callResult:
				t.Fatalf("the call returned %v before the window opened the vault", err)
			}
			closeResult := make(chan error, 1)
			connectionEnd := make(chan struct{})
			go func() {
				defer close(connectionEnd)
				// A connection the server never accepted ends with a reset and not with the end of the stream.
				if _, err := io.Copy(io.Discard, conn); err != nil {
					t.Log(err)
				}
			}()

			go func() { closeResult <- endpoint.Close(context.WithoutCancel(t.Context())) }()

			select {
			case <-connectionEnd:
			case <-time.After(10 * time.Second):
				t.Error("the connection without a request stayed open")
			}
			select {
			case err := <-closeResult:
				t.Fatalf("Close returned %v while a call ran", err)
			default:
			}
			release()
			if err := <-callResult; err != nil {
				t.Errorf("the call that ran during Close returned %v, want its answer", err)
			}
			if err := <-closeResult; err != nil {
				t.Errorf("Close returned %v, want nil", err)
			}
		})
	}
}

func dialEndpoint(t *testing.T, endpoint *Endpoint) net.Conn {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", fmt.Sprintf("127.0.0.1:%d", endpoint.GetPort()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	return conn
}
