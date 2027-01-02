// Package feedback is what a person sends about the app.
package feedback

import "errors"

// ErrNotTaken means the server takes no more feedback for now.
var ErrNotTaken = errors.New("the server takes no more feedback for now")

// Rating is what the person thinks of a reply.
type Rating int

// The ratings of a reply. RatingNone is feedback without one.
const (
	RatingNone Rating = iota
	RatingUp
	RatingDown
)

// Item is one item of feedback. ID is the same on every retry, and Conversation is empty unless the person added it.
type Item struct {
	ID           string
	Topic        string
	Rating       Rating
	Comment      string
	Question     string
	Reply        string
	Model        string
	Platform     string
	AppVersion   string
	Conversation string
}
