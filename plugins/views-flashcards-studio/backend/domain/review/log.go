package review

import "time"

// Rating is how well a card was recalled, one of four values. The user selects
// the rating; the scheduler requires it to space reviews.
type Rating uint8

const (
	// Again is a card that was not recalled at all.
	Again Rating = iota + 1
	// Hard is a card that was recalled, slowly and with effort.
	Hard
	// Good is a card that was recalled.
	Good
	// Easy is a card that was recalled with none.
	Easy
)

// IsValid reports whether a rating is one of the four. Any other value read from a
// file is an unusable line.
func (r Rating) IsValid() bool { return r >= Again && r <= Easy }

func (r Rating) String() string {
	switch r {
	case Again:
		return "again"
	case Hard:
		return "hard"
	case Good:
		return "good"
	case Easy:
		return "easy"
	}
	return "unknown"
}

// CardID is the key a schedule is filed under: the card, by its card id, and one review card of
// the card model that cuts it, by its name in the card model. Each template of the card model
// presents a different prompt, so each has its own schedule. The card id moves with the card
// between decks and vaults; the template name does not, and renaming a review card restarts its
// schedule.
type CardID struct {
	Card     string
	Template string
}

// Answer is one card answered once, or one answer revoked.
//
// It carries its own identifier, so a revocation references it exactly and
// two answers given in the same millisecond remain distinct.
type Answer struct {
	ID         string
	ReviewCard CardID
	At         time.Time
	Rating     Rating
	Took       time.Duration
	Undoes     string
}

// IsUndo reports whether this line takes an answer back and not giving
// one.
func (a Answer) IsUndo() bool { return a.Undoes != "" }

// TimestampLayout is how an instant is written: UTC to the millisecond, so
// the lines of one run sort as text in write order. It carries no offset, so a
// time formatted with it must already be in UTC.
const TimestampLayout = "2006-01-02T15:04:05.000Z"

// ParseTimestamp reads an instant as a line carries it, including the offset.
// The file is text in the user's folder and is copied between machines, so any
// RFC 3339 offset is accepted.
func ParseTimestamp(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
