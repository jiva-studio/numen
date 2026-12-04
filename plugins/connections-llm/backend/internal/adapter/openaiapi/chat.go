package openaiapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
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
	answerBounds
}

// Chat asks the chat completions endpoint of the service for the next turn and sends its frames as they
// arrive: text deltas, then the complete tool calls. It returns why the turn ended. The limit of the request
// is how long the service may stay silent, also before the first byte of its answer; it restarts with every
// line the service sends. A whole reply, and each line of a stream, is read up to maxResponseBytes.
func (g *Gateway) Chat(
	ctx context.Context, call connection.Call, limit time.Duration, request *llm.ChatRequest, send func(*llm.ChatFrame) error,
) (*llm.ChatFinish, error) {
	response, requestCtx, cancel, err := g.openStream(ctx, call, limit, newStreamBody(call, request))
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer closeBody(response.Body)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		g.report(ctx, "/chat/completions", "http_status", response.StatusCode)
		return nil, g.mapStatus(response)
	}
	finish, err := readChatStream(requestCtx, bufio.NewReader(response.Body), limit, send)
	if err != nil {
		var sendError *sendError
		var failure *streamError
		switch {
		case errors.As(err, &sendError):
			return nil, sendError.err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.As(err, &failure):
			g.report(ctx, "/chat/completions", "stream", response.StatusCode)
			return nil, failure.err
		}
		if errors.Is(err, errSilent) {
			g.report(ctx, "/chat/completions", "timeout", response.StatusCode)
		} else {
			g.report(ctx, "/chat/completions", "stream", response.StatusCode)
		}
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	return finish, nil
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

func newStreamBody(call connection.Call, request *llm.ChatRequest) streamBody {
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
		Model: call.Options[llm.OptionModel], Messages: messages, Tools: tools, Stream: true, Temperature: request.Temperature,
		answerBounds: newAnswerBounds(call, int(request.GetMaxTokens())),
	}
}

func (g *Gateway) openStream(
	ctx context.Context, call connection.Call, limit time.Duration, body streamBody,
) (*http.Response, context.Context, context.CancelFunc, error) {
	base, key, isLoopbackRequired, err := readTarget(ctx, call)
	if err != nil {
		return nil, nil, nil, err
	}
	requestCtx, cancel := context.WithCancel(ctx)
	limited := context.WithValue(requestCtx, loopbackOnlyKey{}, isLoopbackRequired)
	request, err := newRequest(limited, endpoint{http.MethodPost, "/chat/completions"}, base, key, body)
	if err != nil {
		cancel()
		return nil, nil, nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	opening, stopOpening := context.WithTimeout(ctx, limit)
	defer stopOpening()
	stopCanceling := context.AfterFunc(opening, cancel)
	response, err := g.clients.get(isLoopbackRequired).Do(request)
	if err != nil {
		stopCanceling()
		cancel()
		failure := getTransportFailure(err)
		if ctx.Err() == nil && opening.Err() != nil {
			failure = failureTimeout
		}
		g.report(ctx, "/chat/completions", failure, 0)
		if ctx.Err() == nil && opening.Err() != nil {
			return nil, nil, nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
		}
		return nil, nil, nil, classifyTransportError(ctx, err)
	}
	if !stopCanceling() {
		closeBody(response.Body)
		cancel()
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}
		g.report(ctx, "/chat/completions", failureTimeout, 0)
		return nil, nil, nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	return response, requestCtx, cancel, nil
}
