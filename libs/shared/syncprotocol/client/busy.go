package client

import (
	"errors"
	"net/http"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

// BusyTransport sends the calls of a client of the server through next, or the default transport when next is nil,
// and fails a call the server takes no call for now, 429 or 503 with a Retry-After in seconds, with
// syncprotocol.RateLimitedError, so that ReadError keeps the wait the server asked for.
type BusyTransport struct {
	Next http.RoundTripper
}

// RoundTrip sends the request and reads a busy answer as syncprotocol.RateLimitedError.
func (t BusyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	response, err := next.RoundTrip(request)
	if err != nil {
		return response, err
	}
	limited, isBusy := syncprotocol.ReadBusyAnswer(response.StatusCode, response.Header)
	if !isBusy {
		return response, nil
	}
	return nil, errors.Join(limited, response.Body.Close())
}
