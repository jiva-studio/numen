package answer

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

// maxConcurrentCalls is how many read-only tool calls of one answer run at once.
const maxConcurrentCalls = 3

// errChat is a turn the model could not be asked for. It stops the run.
var errChat = errors.New("the model could not be asked")

// run is one task worked by the model: the way to ask it, the tools, and where its frames go.
type run struct {
	chat        ports.Chat
	model       conversation.Model
	temperature *float64
	maxTokens   int
	tools       ports.Tools
	offered     []conversation.Tool
	listed      map[string]conversation.Tool
	scope       conversation.Scope
	turns       int
	send        func(*acp.TaskFrame) error
}

func (r *run) answer(ctx context.Context, messages []conversation.Message) ([]conversation.Message, acp.StopReason, error) {
	for index := range r.turns {
		turn, err := r.runTurn(ctx, messages, "message-"+strconv.Itoa(index+1))
		messages = turn.messages
		if err != nil {
			return messages, acp.StopReason_STOP_REASON_UNSPECIFIED, err
		}
		if turn.isDone {
			return messages, turn.reason, nil
		}
	}
	return messages, acp.StopReason_STOP_REASON_MAX_TURN_REQUESTS, nil
}

// turnResult is the state of a run after a turn: the messages, why the turn stopped and whether the run is done.
type turnResult struct {
	messages []conversation.Message
	reason   acp.StopReason
	isDone   bool
}

func (r *run) runTurn(ctx context.Context, messages []conversation.Message, messageID string) (turnResult, error) {
	var unsent error
	emit := func(text string) error {
		if text == "" {
			return nil
		}
		unsent = r.send(&acp.TaskFrame{Update: &acp.TaskFrame_AgentMessageChunk{
			AgentMessageChunk: &acp.MessageChunk{MessageId: messageID, Text: text},
		}})
		return unsent
	}
	reply, err := r.chat.Stream(ctx, conversation.Turn{
		Messages: messages, Tools: r.offered, Temperature: r.temperature, MaxTokens: r.maxTokens, Model: r.model,
	}, emit)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return turnResult{messages: messages, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}, ctxErr
	}
	if unsent != nil {
		return turnResult{messages: messages, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}, unsent
	}
	if err != nil {
		return turnResult{messages: messages, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}, fmt.Errorf("%w: %w", errChat, err)
	}
	message := reply.Message
	if reply.IsCut {
		message.ToolCalls = nil
		return turnResult{messages: append(messages, message), reason: acp.StopReason_STOP_REASON_MAX_TOKENS, isDone: true}, nil
	}
	cleanToolCalls(message.ToolCalls)
	messages = append(messages, message)
	if len(message.ToolCalls) == 0 {
		return turnResult{messages: messages, reason: acp.StopReason_STOP_REASON_END_TURN, isDone: true}, nil
	}
	messages, err = r.runToolCalls(ctx, messages, message.ToolCalls)
	return turnResult{messages: messages, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}, err
}

func cleanToolCalls(calls []conversation.ToolCall) {
	for i := range calls {
		if strings.TrimSpace(calls[i].Arguments) == "" {
			calls[i].Arguments = "{}"
		}
	}
}

func (r *run) runToolCalls(ctx context.Context, messages []conversation.Message, calls []conversation.ToolCall) ([]conversation.Message, error) {
	for start := 0; start < len(calls); {
		end := start + 1
		if r.isReadOnly(calls[start]) {
			for end < len(calls) && r.isReadOnly(calls[end]) {
				end++
			}
		}
		results, err := r.runBatch(ctx, calls[start:end])
		if err != nil {
			return messages, err
		}
		for i, call := range calls[start:end] {
			messages = append(messages, conversation.Message{Role: "tool", ToolCallID: call.ID, Text: results[i], ToolCalls: nil})
		}
		start = end
	}
	return messages, nil
}

// isReadOnly tells whether the tool of the call is listed as one that changes nothing. Any other call runs
// alone, after the calls before it and before the calls after it.
func (r *run) isReadOnly(call conversation.ToolCall) bool {
	tool, isListed := r.listed[call.Name]
	return isListed && tool.IsReadOnly
}

// runBatch runs calls side by side, at most maxConcurrentCalls at once, and returns their results in the
// order of the calls. The first frame that cannot be sent cancels the calls still running.
func (r *run) runBatch(ctx context.Context, calls []conversation.ToolCall) ([]string, error) {
	for _, call := range calls {
		if err := r.send(&acp.TaskFrame{Update: &acp.TaskFrame_ToolCall{ToolCall: describeCall(r.listed, call)}}); err != nil {
			return nil, err
		}
	}
	batchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	batch := &callBatch{mu: sync.Mutex{}, sendMu: sync.Mutex{}, results: make([]string, len(calls)), failure: nil, cancel: cancel}
	slots := make(chan struct{}, maxConcurrentCalls)
	var running sync.WaitGroup
	for i, call := range calls {
		if !acquireSlot(batchCtx, slots) {
			break
		}
		running.Go(func() {
			defer func() { <-slots }()
			text, err := r.callTool(batchCtx, call, &batch.sendMu)
			batch.finish(i, text, err)
		})
	}
	running.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if batch.failure != nil {
		return nil, batch.failure
	}
	return batch.results, nil
}

// acquireSlot takes a free slot, or reports false once ctx is canceled.
func acquireSlot(ctx context.Context, slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	if ctx.Err() != nil {
		<-slots
		return false
	}
	return true
}

// callBatch collects the results of calls that run side by side and the first failure among them.
type callBatch struct {
	mu      sync.Mutex
	sendMu  sync.Mutex
	results []string
	failure error
	cancel  context.CancelFunc
}

func (b *callBatch) finish(index int, text string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.results[index] = text
	if err != nil && b.failure == nil && !errors.Is(err, context.Canceled) {
		b.failure = err
		b.cancel()
	}
}

func (r *run) callTool(ctx context.Context, call conversation.ToolCall, sendMu *sync.Mutex) (string, error) {
	result := conversation.ToolResult{Text: "error: there is no tool " + strconv.Quote(call.Name), IsError: true}
	if _, isListed := r.listed[call.Name]; isListed {
		result = r.tools.CallTool(ctx, call.Name, call.Arguments, r.scope)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	status := acp.ToolCallStatus_TOOL_CALL_STATUS_COMPLETED
	if result.IsError {
		status = acp.ToolCallStatus_TOOL_CALL_STATUS_FAILED
	}
	sendMu.Lock()
	defer sendMu.Unlock()
	if err := r.send(&acp.TaskFrame{Update: &acp.TaskFrame_ToolCallUpdate{
		ToolCallUpdate: &acp.ToolCallUpdate{ToolCallId: call.ID, Status: &status},
	}}); err != nil {
		return "", err
	}
	return result.Text, nil
}
