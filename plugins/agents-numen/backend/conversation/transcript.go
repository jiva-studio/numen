package conversation

import "errors"

// ErrForgotten means the conversation was removed while the task was running.
var ErrForgotten = errors.New("the conversation was deleted")

// TranscriptKey names a conversation in a vault at one revision of its history.
type TranscriptKey struct {
	VaultID    string
	ChatID     string
	Generation uint64
}

// IsDeletedBy includes all conversations of a vault when the deletion names no chat.
func (key TranscriptKey) IsDeletedBy(deletion TranscriptKey) bool {
	return key.VaultID == deletion.VaultID && (deletion.ChatID == "" || key.ChatID == deletion.ChatID)
}
