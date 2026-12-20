package compute

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

const (
	// chatPath is the path of the chat completions endpoint under the address of the server.
	chatPath = "/v1/chat/completions"
	// silenceLimit is how long the server may stay silent in a chat, also before the first byte of its answer.
	silenceLimit = time.Minute
)

type chatToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type streamMessage struct {
	Role       string         `json:"role"`
	Content    *string        `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type toolDefinitionBody struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
	} `json:"function"`
}

type streamBody struct {
	Model       string               `json:"model"`
	Messages    []streamMessage      `json:"messages"`
	Tools       []toolDefinitionBody `json:"tools,omitempty"`
	Stream      bool                 `json:"stream"`
	Temperature *float64             `json:"temperature,omitempty"`
	MaxTokens   int                  `json:"max_tokens,omitempty"`
}

// Chat asks the chat completions endpoint of the server at address for the next turn of the model, made with the
// session of token, and sends its frames as they arrive: text deltas, then the complete tool calls. It returns why the turn
// ended. The server may stay silent for silenceLimit, also before the first byte of its answer. A refused session
// is session.ErrUnauthenticated, a reached limit a session.LimitReachedError and a server that does not answer
// session.ErrUnreachable.
func (s *Server) Chat(
	ctx context.Context, address, token, model string, request *llm.ChatRequest, send func(*llm.ChatFrame) error,
) (*llm.ChatFinish, error) {
	destination, err := getEndpointAt(address, chatPath)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(newStreamBody(model, request))
	if err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	response, err := s.openStream(ctx, requestCtx, cancel, destination, token, body)
	if err != nil {
		return nil, err
	}
	defer closeBody(response.Body)
	// gomutants:disable-next-line EXPRESSION_REMOVE,INTEGER_DECREMENT reason="net/http reads a 1xx answer as interim and no upgrade is asked for, so a final status below 200 never arrives"
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, awaitRead(requestCtx, silenceLimit, func() error { return readStatus(response) }, errors.Join(session.ErrUnreachable, errSilent))
	}
	finish, err := readChatStream(requestCtx, bufio.NewReader(response.Body), silenceLimit, send)
	if err != nil {
		var failedSend *sendError
		switch {
		case errors.As(err, &failedSend):
			return nil, failedSend.err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		}
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	return finish, nil
}

func (s *Server) openStream(
	ctx, requestCtx context.Context, cancel context.CancelFunc, destination, token string, body []byte,
) (*http.Response, error) {
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, destination, bytes.NewReader(body))
	// gomutants:disable-next-line BRANCH_IF reason="the destination was parsed by getEndpointAt, the method is a constant and the context comes from context.WithCancel, so the request is always made"
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	opening, stopOpening := context.WithTimeout(ctx, silenceLimit)
	defer stopOpening()
	stopCanceling := context.AfterFunc(opening, cancel)
	response, err := s.http.Do(request)
	if err != nil {
		// gomutants:disable-next-line STATEMENT_REMOVE reason="after a failed request the cancel it holds back only ends the request that already failed"
		stopCanceling()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	if !stopCanceling() {
		closeBody(response.Body)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.Join(session.ErrUnreachable, errSilent)
	}
	return response, nil
}

func newStreamMessage(one *llm.ChatMessage) streamMessage {
	text := one.GetText()
	message := streamMessage{Role: one.GetRole(), Content: nil, ToolCalls: nil, ToolCallID: one.GetToolCallId()}
	if text != "" || len(one.GetToolCalls()) == 0 {
		message.Content = &text
	}
	for _, tool := range one.GetToolCalls() {
		message.ToolCalls = append(message.ToolCalls, chatToolCall{
			ID: tool.GetId(), Type: "function", Function: chatToolFunction{Name: tool.GetName(), Arguments: tool.GetArgumentsJson()},
		})
	}
	return message
}

func newStreamBody(model string, request *llm.ChatRequest) streamBody {
	messages := make([]streamMessage, len(request.GetMessages()))
	for i, one := range request.GetMessages() {
		messages[i] = newStreamMessage(one)
	}
	tools := make([]toolDefinitionBody, len(request.GetTools()))
	for i, one := range request.GetTools() {
		tools[i].Type = "function"
		tools[i].Function.Name, tools[i].Function.Description = one.GetName(), one.GetDescription()
		if parameters := one.GetParametersJson(); parameters != "" {
			tools[i].Function.Parameters = json.RawMessage(parameters)
		}
	}
	return streamBody{
		Model: model, Messages: messages, Tools: tools, Stream: true, Temperature: request.Temperature,
		MaxTokens: int(request.GetMaxTokens()),
	}
}
