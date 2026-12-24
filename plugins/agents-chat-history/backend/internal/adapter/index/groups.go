package index

import (
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func validateGroups(fragments []ports.Fragment) error {
	turns := make(map[string]int)
	runs := make(map[int]string)
	for _, part := range fragments {
		if part.Selector == "" {
			if part.RunID != "" || part.Turn != -1 {
				return conversation.ErrInvalid
			}
			continue
		}
		if part.Turn < 0 || !conversation.IsID(part.Selector) || !conversation.IsID(part.RunID) {
			return conversation.ErrInvalid
		}
		if turn, exists := turns[part.RunID]; exists && turn != part.Turn {
			return conversation.ErrInvalid
		}
		if run, exists := runs[part.Turn]; exists && run != part.RunID {
			return conversation.ErrInvalid
		}
		turns[part.RunID] = part.Turn
		runs[part.Turn] = part.RunID
	}
	return nil
}
