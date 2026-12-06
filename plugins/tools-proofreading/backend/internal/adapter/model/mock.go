//go:build numen_debug

package model

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
)

// MockMark is appended by the mock proofreader to the end of every line in the prompt.
const MockMark = "[proofread]"

// CompleteMock answers the last message of a request as a proofreader would, with every numbered
// line of the prompt returned marked.
func CompleteMock(ctx context.Context, request *llm.CompleteRequest) (*llm.CompleteResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	messages := request.GetMessages()
	if len(messages) == 0 {
		return &llm.CompleteResult{}, nil
	}
	var rows []string
	segments := strings.Split(messages[len(messages)-1].GetText(), numbered.Opens)
	for _, segment := range segments[1:] {
		number, text, ok := strings.Cut(segment, numbered.Closes)
		if _, err := strconv.Atoi(number); !ok || err != nil {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		rows = append(rows, number+"|"+text+" "+MockMark)
	}
	return &llm.CompleteResult{Text: strings.Join(rows, "\n")}, nil
}

// WithMock returns a Completer that answers with the mock proofreader where the settings hold no
// connection, and asks complete otherwise.
func WithMock(complete Completer) Completer {
	return func(ctx context.Context, request *llm.CompleteRequest, priority connection.Priority) (*llm.CompleteResult, error) {
		result, err := complete(ctx, request, priority)
		if errors.Is(err, connection.ErrNoConnection) {
			return CompleteMock(ctx, request)
		}
		return result, err
	}
}
