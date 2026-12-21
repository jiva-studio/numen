// Package relay describes the channels for linking devices and exchanging invitations.
package relay

import (
	"errors"
	"time"
)

// ErrChannelGone means the channel is no longer available.
var ErrChannelGone = errors.New("the link channel is gone")

// ErrLinkBusy means a device is already waiting on that side of the channel.
var ErrLinkBusy = errors.New("another device is waiting on the link channel")

// Side is one of the two devices of a link.
type Side uint8

const (
	// Displayer is the device that shows the QR code.
	Displayer Side = 1
	// Scanner is the device that reads the QR code.
	Scanner Side = 2
)

// Channel is the relay channel and its expiry.
type Channel struct {
	ID        []byte
	ExpiresAt time.Time
}

// Message is a sealed message in the order it was posted.
type Message struct {
	Seq  uint32
	Body []byte
}

// Messages contains the available messages and whether the channel ended.
type Messages struct {
	Messages []Message
	IsClosed bool
}
