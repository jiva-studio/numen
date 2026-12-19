package accountprotocol

import (
	"errors"
	"fmt"
)

// MaxRequestID is the most bytes of the request_id of a call that changes the subscription.
const MaxRequestID = 64

// ErrInvalidRequestID means a request_id is empty, longer than MaxRequestID or holds a byte other than an ASCII
// letter, a digit, '-' and '_'.
var ErrInvalidRequestID = errors.New("the request id is invalid")

// CheckRequestID returns nil for a request_id the protocol allows. The error never holds the id.
func CheckRequestID(id string) error {
	if id == "" || len(id) > MaxRequestID {
		return fmt.Errorf("%w: it has %d bytes", ErrInvalidRequestID, len(id))
	}
	for index := range len(id) {
		if !isRequestIDByte(id[index]) {
			return fmt.Errorf("%w: byte %d", ErrInvalidRequestID, index)
		}
	}
	return nil
}

func isRequestIDByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_'
}
