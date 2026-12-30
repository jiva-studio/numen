// Package httpclient makes the HTTP clients the plugin calls its servers with.
package httpclient

import (
	"net/http"
	"time"
)

// requestTimeout bounds one call of a server that sends and answers little.
const requestTimeout = time.Minute

// New returns the client for calls that send and answer little.
func New() *http.Client {
	client := NewStream()
	client.Timeout = requestTimeout
	return client
}

// NewStream returns the client for calls without a bound on their time: a chat streams for as long as the model writes,
// and the chat bounds how long the server stays silent; a dictation streams for as long as the session is written, and a
// recording of hours takes hours to send.
func NewStream() *http.Client {
	return &http.Client{
		// A session sent to an https address never goes on to another address in clear text.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
