package conversation

import (
	"cmp"
	"slices"
	"time"
)

// Name is the title a person gave a chat.
type Name struct {
	Title   string
	GivenAt time.Time
}

// BuildChat returns the chat the turns make, in the order the questions were asked.
func BuildChat(turns []Turn, name Name) Chat {
	ordered := slices.SortedFunc(slices.Values(turns), func(left, right Turn) int {
		return cmp.Or(left.WrittenAt.Compare(right.WrittenAt), cmp.Compare(left.Reference.RunID, right.Reference.RunID))
	})
	var chat Chat
	for _, turn := range ordered {
		chat = chat.AddTurn(turn)
	}
	return chat.SetName(name)
}

// AddTurn returns the chat with the turn at its end, or with the new state of a turn it has.
func (c Chat) AddTurn(turn Turn) Chat {
	if len(c.Turns) == 0 {
		c.Summary = Summary{Revision: c.Summary.Revision, ChatID: turn.ChatID, Title: GetTitle(turn.Question),
			CreatedAt: turn.WrittenAt, LastMessageAt: turn.WrittenAt, LastModifiedAt: turn.WrittenAt}
	}
	if !slices.Contains(c.Turns, turn.Reference) {
		c.Turns = append(slices.Clip(c.Turns), turn.Reference)
	}
	c.Summary.LastMessageAt = getLatest(c.Summary.LastMessageAt, turn.WrittenAt, turn.AnsweredAt)
	c.Summary.LastModifiedAt = getLatest(c.Summary.LastModifiedAt, turn.WrittenAt, turn.ModifiedAt)
	return c
}

// SetName returns the chat under the name, or unchanged where no name was given.
func (c Chat) SetName(name Name) Chat {
	if name.Title == "" {
		return c
	}
	c.Summary.Title = name.Title
	c.Summary.LastModifiedAt = getLatest(c.Summary.LastModifiedAt, name.GivenAt)
	return c
}

// FindTurn returns the position of the run, or -1.
func (c Chat) FindTurn(runID string) int {
	return slices.IndexFunc(c.Turns, func(ref Reference) bool { return ref.RunID == runID })
}

// IsSame reports whether both chats have the same turns, title and dates, at any revision.
func (c Chat) IsSame(other Chat) bool {
	left, right := c.Summary, other.Summary
	return slices.Equal(c.Turns, other.Turns) && left.Title == right.Title && left.CreatedAt.Equal(right.CreatedAt) &&
		left.LastMessageAt.Equal(right.LastMessageAt) && left.LastModifiedAt.Equal(right.LastModifiedAt)
}

// PutChat stores the chat at the next revision.
func (c *Catalog) PutChat(chat Chat) {
	c.Revision++
	chat.Summary.Revision = c.Revision
	c.Chats[chat.Summary.ChatID] = chat
}

// IsDeleted reports whether the chat was removed and did not return.
func (c *Catalog) IsDeleted(id string) bool {
	_, isThere := c.Chats[id]
	return c.Deleted[id] && !isThere
}

// HasTurnsOf reports whether the chat has every turn of the other one.
func (c Chat) HasTurnsOf(other Chat) bool {
	return !slices.ContainsFunc(other.Turns, func(ref Reference) bool { return !slices.Contains(c.Turns, ref) })
}

// RemoveChat records the deletion of the chat at the next revision.
func (c *Catalog) RemoveChat(id string) {
	c.Revision++
	delete(c.Chats, id)
	delete(c.Waits, id)
	c.Deleted[id] = true
}

func getLatest(times ...time.Time) time.Time {
	return slices.MaxFunc(times, time.Time.Compare)
}
