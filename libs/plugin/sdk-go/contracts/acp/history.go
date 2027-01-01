package acp

import (
	"strconv"
	"strings"
)

// GetHistoryPrompt formats the saved conversation for a fresh session. The most recent whole turns fit in the
// same text budget as the asking window. The speaker labels and quoted text distinguish history from the prompt.
func GetHistoryPrompt(request *TaskRequest) string {
	if request.GetSavedTurn().GetParentId() == "" || len(request.GetHistory()) == 0 {
		return ""
	}
	const maxSize = 256 << 10
	remaining := maxSize - len(request.GetPrompt())
	for _, note := range request.GetContextNotes() {
		remaining -= len(note.GetText())
	}
	history := request.GetHistory()
	start := len(history)
	for index := len(history) - 1; index >= 0; index-- {
		message := history[index]
		remaining -= len(message.GetText())
		if remaining < 0 {
			break
		}
		if message.GetRole() == HistoryRole_HISTORY_ROLE_PERSON {
			start = index
		}
	}
	if start == len(history) {
		return ""
	}
	var text strings.Builder
	text.WriteString("Previous conversation for context only. Do not repeat earlier actions.\n")
	for _, message := range history[start:] {
		switch message.GetRole() {
		case HistoryRole_HISTORY_ROLE_PERSON:
			text.WriteString("Person: ")
		case HistoryRole_HISTORY_ROLE_AGENT:
			text.WriteString("Agent: ")
		default:
			continue
		}
		text.WriteString(strconv.Quote(message.GetText()))
		text.WriteByte('\n')
	}
	return text.String()
}
