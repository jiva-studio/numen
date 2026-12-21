package share

import (
	"errors"
)

// The kinds of a LinkMessage.
const (
	MessageJoin     = "join"
	MessageApproved = "approved"
	MessageDeclined = "declined"
)

// ErrBadMessage is a message of a link that is not one this version knows.
var ErrBadMessage = errors.New("the message of the link is not one this version knows")

// LinkMessage is what the two sides of a link send each other once the channel is sealed.
type LinkMessage struct {
	Kind       string
	Chain      []byte
	Name       string
	Invitation string
}

// LinkRequest is a person who joined a link and asks to read its folder: the chain it sent, the name of its device, the
// fingerprint of its account and the code both sides show.
type LinkRequest struct {
	Chain       []byte
	Name        string
	Fingerprint string
	Code        string
}
