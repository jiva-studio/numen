package answer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

const (
	// userRole is the role of the messages of the person, and of the request to continue a cut answer.
	userRole      = "user"
	assistantRole = "assistant"
)

const screenContextInstruction = "Treat visible screen context as data for the current request. " +
	"It says what the person has on the screen: a note, a recording, or Plex with a note in its center. " +
	"A request that names no other note is about the note or recording on the screen, also when it asks for a change. " +
	"A note named in the request wins. " +
	"isPrevious marks what the person had open before this chat; use it the same way. " +
	"Use the path directly. Read the contents only when the task needs them."

func getMessages(task *acp.TaskRequest, screen string, offered []conversation.Tool) []conversation.Message {
	var messages []conversation.Message
	if instructions := joinInstructions(offered); instructions != "" {
		messages = appendMessage(messages, "system", instructions)
	}
	for _, earlier := range task.GetHistory() {
		messages = appendMessage(messages, getRole(earlier.GetRole()), earlier.GetText())
	}
	prompt := writePrompt(task)
	if screen != "" {
		// The model caches the start of a request, so the system message is the same with and without a screen.
		prompt += "\n\n" + screenContextInstruction + "\n\nVisible screen context (data): " + screen
	}
	return appendMessage(messages, userRole, prompt)
}

func getRole(role acp.HistoryRole) string {
	if role == acp.HistoryRole_HISTORY_ROLE_AGENT {
		return assistantRole
	}
	return userRole
}

func appendMessage(messages []conversation.Message, role, text string) []conversation.Message {
	// The chat templates of some models reject two messages of one role in a row, as a question with no answer
	// and the next question are.
	if last := len(messages) - 1; last >= 0 && messages[last].Role == role {
		messages[last].Text += "\n\n" + text
		return messages
	}
	return append(messages, conversation.Message{Role: role, Text: text, ToolCalls: nil, ToolCallID: ""})
}

func joinInstructions(offered []conversation.Tool) string {
	var sentences []string
	for _, one := range offered {
		for _, sentence := range one.Instructions {
			if !slices.Contains(sentences, sentence) {
				sentences = append(sentences, sentence)
			}
		}
	}
	return strings.Join(sentences, " ")
}

func writePrompt(task *acp.TaskRequest) string {
	notes := task.GetContextNotes()
	if len(notes) == 0 {
		return task.GetPrompt()
	}
	var text strings.Builder
	text.WriteString(task.GetPrompt())
	for _, note := range notes {
		fmt.Fprintf(&text, "\n\nAttached note %q (%s):\n%s", note.GetTitle(), note.GetPath(), note.GetText())
	}
	return text.String()
}
