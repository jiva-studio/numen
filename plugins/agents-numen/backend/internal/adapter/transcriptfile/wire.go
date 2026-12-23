package transcriptfile

import "github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"

type storedMessage struct {
	Role       string           `json:"role"`
	Text       string           `json:"text,omitempty"`
	ToolCalls  []storedToolCall `json:"toolCalls,omitempty"`
	ToolCallID string           `json:"toolCallId,omitempty"`
}

type storedToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	About     string `json:"about,omitempty"`
	Path      string `json:"path,omitempty"`
}

func createDocument(messages []conversation.Message) []storedMessage {
	stored := make([]storedMessage, len(messages))
	for i, one := range messages {
		stored[i] = storedMessage{Role: one.Role, Text: one.Text, ToolCalls: nil, ToolCallID: one.ToolCallID}
		for _, call := range one.ToolCalls {
			stored[i].ToolCalls = append(stored[i].ToolCalls, storedToolCall(call))
		}
	}
	return stored
}

func readDocument(stored []storedMessage) []conversation.Message {
	messages := make([]conversation.Message, len(stored))
	for i, one := range stored {
		messages[i] = conversation.Message{Role: one.Role, Text: one.Text, ToolCalls: nil, ToolCallID: one.ToolCallID}
		for _, call := range one.ToolCalls {
			messages[i].ToolCalls = append(messages[i].ToolCalls, conversation.ToolCall(call))
		}
	}
	return messages
}
