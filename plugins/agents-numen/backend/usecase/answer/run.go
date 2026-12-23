package answer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

// maxConcurrentCalls is how many adjacent read-only tool calls of one answer run at once. A call of any
// other tool runs alone, after the calls before it end.
const maxConcurrentCalls = 3

// errChat is a turn the model could not be asked for. It stops the run.
var errChat = errors.New("the model could not be asked")

// continueInstruction follows an answer the length limit of the model cut off. The person and the kept transcript do
// not see it.
const continueInstruction = "The length limit cut off your last message. Continue it from the exact place it stopped: " +
	"repeat nothing and do not mention the cut. A tool call that was cut off did not run; make it again with shorter arguments."

// run is one task worked by the model: the way to ask it, the tools, and where its frames go.
type run struct {
	chat        ports.Chat
	model       conversation.Model
	sessionID   string
	temperature *float64
	tools       ports.Tools
	offered     []conversation.Tool
	listed      map[string]conversation.Tool
	scope       conversation.Scope
	turns       int
	send        func(*acp.TaskFrame) error
}

func (r *run) answer(ctx context.Context, messages []conversation.Message) ([]conversation.Message, acp.StopReason, error) {
	cut := cutAnswer{messageID: "", text: "", isResumed: false}
	for index := range r.turns {
		if cut.messageID == "" {
			cut.messageID = "message-" + strconv.Itoa(index+1)
		}
		turn, err := r.runTurn(ctx, messages, cut)
		messages, cut = turn.messages, turn.cut
		if err != nil {
			return messages, acp.StopReason_STOP_REASON_UNSPECIFIED, err
		}
		if turn.isDone {
			return messages, turn.reason, nil
		}
	}
	return appendCut(messages, cut), acp.StopReason_STOP_REASON_MAX_TURN_REQUESTS, nil
}

// cutAnswer is the answer a request continues: the message the person reads and its text so far. isResumed is set once
// the length limit of the model cut it off.
type cutAnswer struct {
	messageID string
	text      string
	isResumed bool
}

func appendCut(messages []conversation.Message, cut cutAnswer) []conversation.Message {
	if cut.text == "" {
		return messages
	}
	return append(messages, conversation.Message{Role: "assistant", Text: cut.text, ToolCalls: nil, ToolCallID: ""})
}

func writeRequest(messages []conversation.Message, cut cutAnswer) []conversation.Message {
	if !cut.isResumed {
		return messages
	}
	return append(appendCut(slices.Clone(messages), cut),
		conversation.Message{Role: userRole, Text: continueInstruction, ToolCalls: nil, ToolCallID: ""})
}

// turnResult is the state of a run after a turn: the messages, the answer to continue, why the turn stopped and
// whether the run is done.
type turnResult struct {
	messages []conversation.Message
	cut      cutAnswer
	reason   acp.StopReason
	isDone   bool
}

func (r *run) runTurn(ctx context.Context, messages []conversation.Message, cut cutAnswer) (turnResult, error) {
	stopped := turnResult{messages: messages, cut: cut, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}
	var unsent error
	emit := func(text string) error {
		if text == "" {
			return nil
		}
		unsent = r.send(&acp.TaskFrame{Update: &acp.TaskFrame_AgentMessageChunk{
			AgentMessageChunk: &acp.MessageChunk{MessageId: cut.messageID, Text: text},
		}})
		return unsent
	}
	reply, err := r.chat.Stream(ctx, conversation.Turn{
		Messages: writeRequest(messages, cut), Tools: r.offered, Temperature: r.temperature, Model: r.model, SessionID: r.sessionID,
	}, emit)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return stopped, ctxErr
	}
	if unsent != nil {
		return stopped, unsent
	}
	if err != nil {
		return stopped, fmt.Errorf("%w: %w", errChat, err)
	}
	message := reply.Message
	if reply.IsCut {
		return readCut(messages, cut, message.Text), nil
	}
	message.Text = cut.text + message.Text
	none := cutAnswer{messageID: "", text: "", isResumed: false}
	cleanToolCalls(message.ToolCalls)
	messages = append(messages, message)
	if len(message.ToolCalls) == 0 {
		return turnResult{messages: messages, cut: none, reason: acp.StopReason_STOP_REASON_END_TURN, isDone: true}, nil
	}
	messages, err = r.runToolCalls(ctx, messages, message.ToolCalls)
	return turnResult{messages: messages, cut: none, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}, err
}

// readCut ends the run when a continuation adds no text: the next one would be cut off at the same place.
func readCut(messages []conversation.Message, cut cutAnswer, added string) turnResult {
	if cut.isResumed && added == "" {
		return turnResult{messages: appendCut(messages, cut), cut: cut, reason: acp.StopReason_STOP_REASON_MAX_TOKENS, isDone: true}
	}
	cut.text += added
	cut.isResumed = true
	return turnResult{messages: messages, cut: cut, reason: acp.StopReason_STOP_REASON_UNSPECIFIED, isDone: false}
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

func (r *run) isReadOnly(call conversation.ToolCall) bool {
	tool, isListed := r.listed[call.Name]
	return isListed && tool.IsReadOnly
}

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

// callBatch collects the results of calls that run side by side, in the order of the calls, and the first
// failure among them, which cancels the calls still running.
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
