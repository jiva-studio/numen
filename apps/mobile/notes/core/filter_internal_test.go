package core

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/iotest"

	"google.golang.org/protobuf/proto"
)

// filterToken is the token the phone hands its page in the tests of the filters in front of the core.
const filterToken = "test-token"

// coreBehindFilter stands for the handler of the core behind a filter: it records each request that reaches it and
// answers as it is told.
type coreBehindFilter struct {
	t           *testing.T
	contentType string
	status      int
	answer      []byte
	calls       int
	request     *http.Request
	body        []byte
}

func (c *coreBehindFilter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.calls++
	c.request = r
	body, err := io.ReadAll(r.Body)
	if err != nil {
		c.t.Errorf("the core read the request: %v", err)
	}
	c.body = body
	if c.contentType != "" {
		w.Header().Set("Content-Type", c.contentType)
	}
	if c.status != 0 {
		w.WriteHeader(c.status)
	}
	if _, err := w.Write(c.answer); err != nil {
		c.t.Errorf("the core answered: %v", err)
	}
}

func newFilterRequest(t *testing.T, path, contentType string, body io.Reader, hasToken bool) *http.Request {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, body)
	request.ContentLength = -1
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if hasToken {
		request.Header.Set("Authorization", "Bearer "+filterToken)
	}
	return request
}

// padJSON pads a JSON request with spaces to size bytes.
func padJSON(t *testing.T, text string, size int) []byte {
	t.Helper()
	if len(text) > size {
		t.Fatalf("the request %q is longer than %d bytes", text, size)
	}
	return append([]byte(text), bytes.Repeat([]byte(" "), size-len(text))...)
}

// cutAfterMessage is a binary request that holds message and then a field that cannot be read.
func cutAfterMessage(t *testing.T, message proto.Message) []byte {
	t.Helper()
	body, err := proto.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return append(body, 0xff)
}

// failAfter reads text and then fails, as a connection that drops in the middle of a request.
func failAfter(text string) io.Reader {
	return io.MultiReader(bytes.NewReader([]byte(text)), iotest.ErrReader(errors.New("the connection dropped")))
}
