// Package model asks the connections of the plugin through the host.
package model

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/usecase/proofread"
)

// Completer asks the connections of the plugin to complete a request.
type Completer func(ctx context.Context, request *llm.CompleteRequest, priority connection.Priority) (*llm.CompleteResult, error)

// NewCompleter returns the Completer that asks the rows of the plugin through caller.
func NewCompleter(caller connection.Caller) Completer {
	return func(ctx context.Context, request *llm.CompleteRequest, priority connection.Priority) (*llm.CompleteResult, error) {
		return llm.Complete(ctx, caller, request, priority)
	}
}

// NewAsk returns the function that asks the model one question. A person waits for the answer, so
// the request is interactive.
func NewAsk(complete Completer) func(ctx context.Context, instruction, prompt string) (string, error) {
	return func(ctx context.Context, instruction, prompt string) (string, error) {
		result, err := complete(ctx, &llm.CompleteRequest{
			Messages: []*llm.Message{
				{Role: "system", Text: instruction},
				{Role: "user", Text: prompt},
			},
		}, connection.PriorityInteractive)
		if errors.Is(err, connection.ErrNoConnection) {
			return "", proofread.ErrNoConnection
		}
		if err != nil {
			return "", err
		}
		return result.GetText(), nil
	}
}
