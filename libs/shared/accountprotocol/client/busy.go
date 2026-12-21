package client

import (
	"errors"
	"net/http"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
)

// BusyTransport sends the calls of a client of the server through next, or the default transport when next is nil,
// and fails a call the server takes no call for now, 429 or 503 with a Retry-After in seconds, with
// accountprotocol.RateLimitedError, so that ReadError keeps the wait the server asked for.
type BusyTransport struct {
	Next http.RoundTripper
}

// RoundTrip sends the request and reads a busy answer as accountprotocol.RateLimitedError.
func (t BusyTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}
	response, err := next.RoundTrip(request)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="http.Client drops the response of a round trip that returns an error"
		return response, err
	}
	limited, isBusy := accountprotocol.ReadBusyAnswer(response.StatusCode, response.Header)
	if !isBusy {
		return response, nil
	}
	return nil, errors.Join(limited, response.Body.Close())
}
