package accountprotocol

import "errors"

// ErrUpdateRequired means the server needs another protocol version than the client has.
var ErrUpdateRequired = errors.New("the server needs another version of Numen")
