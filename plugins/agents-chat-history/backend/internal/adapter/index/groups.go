package index

import (
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func validateGroups(fragments []ports.Fragment) error {
	turns := make(map[string]int)
	runs := make(map[int]string)
	for _, part := range fragments {
		if !isValidGroup(part) {
			return conversation.ErrInvalid
		}
		if part.Selector == "" {
			continue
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

func isValidGroup(part ports.Fragment) bool {
	if part.Selector == "" {
		return part.RunID == "" && part.Turn == -1
	}
	return part.Turn >= 0 && conversation.IsID(part.Selector) && conversation.IsID(part.RunID)
}
