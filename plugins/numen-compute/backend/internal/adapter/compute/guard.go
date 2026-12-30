package compute

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
)

// Gate lets a request with content through while the person allows it.
type Gate interface {
	// Open returns a channel that closes once the permission is withdrawn, or permission.ErrNotAllowed.
	Open() (<-chan struct{}, error)
}

// Guard returns client with every request that can carry content passing gate first. Only the list of models and the
// usage pass without it, so a new endpoint is closed until it is listed. A withdrawn permission ends the requests that
// run with permission.ErrNotAllowed.
func Guard(client *http.Client, gate Gate) *http.Client {
	guarded := *client
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	guarded.Transport = guard{next: next, gate: gate}
	return &guarded
}

type guard struct {
	next http.RoundTripper
	gate Gate
}

func (g guard) RoundTrip(request *http.Request) (*http.Response, error) {
	if isWithoutContent(request) {
		return g.next.RoundTrip(request)
	}
	withdrawn, err := g.gate.Open()
	if err != nil {
		if request.Body != nil {
			err = errors.Join(err, request.Body.Close())
		}
		return nil, err
	}
	ctx, cancel := context.WithCancel(request.Context())
	stop := follow(withdrawn, cancel)
	end := func() {
		stop()
		cancel()
	}
	response, err := g.next.RoundTrip(request.WithContext(ctx))
	if err != nil {
		end()
		return nil, readGuardedError(withdrawn, err)
	}
	body := response.Body
	connection, isUpgraded := body.(io.Writer)
	if !isUpgraded {
		response.Body = guardedBody{ReadCloser: body, withdrawn: withdrawn, end: end}
		return response, nil
	}
	// The context of a request does not reach the connection it was upgraded to, so closing it ends the stream.
	stopConnection := follow(withdrawn, func() { closeBody(body) })
	endConnection := func() {
		stopConnection()
		end()
	}
	response.Body = guardedConnection{guardedBody: guardedBody{ReadCloser: body, withdrawn: withdrawn, end: endConnection}, writer: connection}
	return response, nil
}

func isWithoutContent(request *http.Request) bool {
	return request.Method == http.MethodGet &&
		(strings.HasSuffix(request.URL.Path, modelsPath) || strings.HasSuffix(request.URL.Path, usagePath))
}

// follow runs end once withdrawn closes, unless the returned function is called before.
func follow(withdrawn <-chan struct{}, end func()) func() {
	stopped := make(chan struct{})
	go func() {
		select {
		case <-withdrawn:
			end()
		case <-stopped:
		}
	}()
	return sync.OnceFunc(func() { close(stopped) })
}

func readGuardedError(withdrawn <-chan struct{}, err error) error {
	if isClosed(withdrawn) {
		return errors.Join(permission.ErrNotAllowed, err)
	}
	return err
}

func isClosed(withdrawn <-chan struct{}) bool {
	select {
	case <-withdrawn:
		return true
	default:
		return false
	}
}

// guardedBody is the body of an answer, which ends once the permission is withdrawn.
type guardedBody struct {
	io.ReadCloser
	withdrawn <-chan struct{}
	end       func()
}

func (b guardedBody) Read(into []byte) (int, error) {
	n, err := b.ReadCloser.Read(into)
	if err == nil || errors.Is(err, io.EOF) {
		return n, err
	}
	return n, readGuardedError(b.withdrawn, err)
}

func (b guardedBody) Close() error {
	defer b.end()
	return b.ReadCloser.Close()
}

// guardedConnection is the connection a request was upgraded to, which takes nothing once the permission is withdrawn.
type guardedConnection struct {
	guardedBody
	writer io.Writer
}

func (c guardedConnection) Write(content []byte) (int, error) {
	if isClosed(c.withdrawn) {
		return 0, permission.ErrNotAllowed
	}
	n, err := c.writer.Write(content)
	if err != nil {
		return n, readGuardedError(c.withdrawn, err)
	}
	return n, nil
}
