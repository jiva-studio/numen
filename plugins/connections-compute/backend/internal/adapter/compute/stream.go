package compute

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

// sendError is a send that failed: the receiver of the frames is gone.
type sendError struct{ err error }

func (e *sendError) Error() string { return e.err.Error() }

// streamError is a failure the service reported inside the stream.
type streamError struct{ err error }

func (e *streamError) Error() string { return e.err.Error() }

var (
	errStreamEnded = errors.New("the stream ended before the turn did")
	// errInvalidStream is a stream with a line too long or a tool call out of bounds.
	errInvalidStream = errors.New("the Compute server sent a stream that cannot be read")
	// errStreamFailure is a failure the server reported inside the stream.
	errStreamFailure = errors.New("the Compute server reported a failure in the stream")
)

type streamPiece struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string        `json:"content"`
			ToolCalls []streamPiece `json:"tool_calls"`
		} `json:"delta"`
		Message      *streamedMessage `json:"message"`
		FinishReason string           `json:"finish_reason"`
	} `json:"choices"`
	Error json.RawMessage `json:"error"`
}

// maxStreamedCalls is the highest index plus one a streamed tool call may have.
const maxStreamedCalls = 128

type chatReader struct {
	send   func(*llm.ChatFrame) error
	calls  []*llm.ToolCall
	finish string
	reason llm.FinishReason
	isDone bool
}

// errSilent is a service that sent nothing for as long as the limit of the request.
var errSilent = errors.New("the service stayed silent")

type streamLine struct {
	raw []byte
	err error
}

func readLines(ctx context.Context, reader *bufio.Reader) <-chan streamLine {
	lines := make(chan streamLine)
	go func() {
		defer close(lines)
		for {
			raw, err := readLine(reader)
			select {
			case lines <- streamLine{raw: raw, err: err}:
			case <-ctx.Done():
				return
			}
			// gomutants:disable-next-line BRANCH_IF reason="the reader returns the same error again and the channel is read only up to the first error, so the next send waits for the end of the request instead"
			if err != nil {
				return
			}
		}
	}()
	return lines
}

func readLine(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		piece, err := reader.ReadSlice('\n')
		if len(line)+len(piece) > maxResponseBytes {
			return nil, &streamError{err: errInvalidStream}
		}
		line = append(line, piece...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

func readWholeReply(reader *bufio.Reader, state *chatReader) (*llm.ChatFinish, error) {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	answer, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(answer) > maxResponseBytes {
		return nil, &streamError{err: errInvalidStream}
	}
	if err := state.read(answer); err != nil {
		return nil, err
	}
	if !state.isDone {
		return nil, errStreamEnded
	}
	return &llm.ChatFinish{Reason: state.reason}, nil
}

func readChatStream(ctx context.Context, reader *bufio.Reader, wait time.Duration, send func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	state := &chatReader{send: send, calls: nil, finish: "", reason: llm.FinishReason_FINISH_REASON_STOP, isDone: false}
	isWhole, err := awaitFirstByte(ctx, reader, wait)
	// gomutants:disable-next-line BRANCH_IF reason="the reply is then read as a stream, and the first wait for a line ends with the same cancel or silence"
	if err != nil {
		return nil, err
	}
	if isWhole {
		return awaitWholeReply(ctx, reader, state, wait)
	}
	lines := readLines(ctx, reader)
	var data bytes.Buffer
	for !state.isDone {
		one, err := awaitLine(ctx, lines, wait)
		if err != nil {
			return nil, err
		}
		if err := state.takeLine(&data, one); err != nil {
			return nil, err
		}
	}
	return &llm.ChatFinish{Reason: state.reason}, nil
}

func awaitLine(ctx context.Context, lines <-chan streamLine, wait time.Duration) (streamLine, error) {
	waiting, stop := context.WithTimeout(ctx, wait)
	defer stop()
	select {
	case one := <-lines:
		return one, nil
	case <-waiting.Done():
		if ctx.Err() != nil {
			return streamLine{}, ctx.Err()
		}
		return streamLine{}, errSilent
	}
}

func awaitWholeReply(ctx context.Context, reader *bufio.Reader, state *chatReader, wait time.Duration) (*llm.ChatFinish, error) {
	type whole struct {
		finish *llm.ChatFinish
		err    error
	}
	read := func() whole {
		finish, err := readWholeReply(reader, state)
		return whole{finish: finish, err: err}
	}
	one := awaitRead(ctx, wait, read, whole{finish: nil, err: errSilent})
	return one.finish, one.err
}

func awaitRead[T any](ctx context.Context, wait time.Duration, read func() T, silent T) T {
	// The body has no deadline of its own once its header arrived. The caller ends the request on return, which ends a
	// read still running.
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="one value is sent once: a larger buffer changes nothing, and without one the reader blocks after the silence with no effect the caller sees"
	done := make(chan T, 1)
	go func() { done <- read() }()
	waiting, stop := context.WithTimeout(ctx, wait)
	defer stop()
	select {
	case one := <-done:
		return one
	case <-waiting.Done():
		return silent
	}
}

func awaitFirstByte(ctx context.Context, reader *bufio.Reader, wait time.Duration) (bool, error) {
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="one value is sent once: a larger buffer changes nothing, and without one the sender blocks after the silence with no effect the caller sees"
	peeked := make(chan bool, 1)
	go func() { peeked <- isWholeReply(reader) }()
	waiting, stop := context.WithTimeout(ctx, wait)
	defer stop()
	select {
	case isWhole := <-peeked:
		return isWhole, nil
	case <-waiting.Done():
		if ctx.Err() != nil {
			// gomutants:disable-next-line RETURN_TRUE,RETURN_ERROR_NIL reason="the caller reads no flag beside an error, and without the error the reply is read as a stream whose first wait ends with the same cancel or silence"
			return false, ctx.Err()
		}
		// gomutants:disable-next-line RETURN_TRUE,RETURN_ERROR_NIL reason="the caller reads no flag beside an error, and without the error the reply is read as a stream whose first wait ends with the same cancel or silence"
		return false, errSilent
	}
}

func (r *chatReader) takeLine(data *bytes.Buffer, one streamLine) error {
	line := bytes.TrimRight(one.raw, "\r\n")
	if field, ok := bytes.CutPrefix(line, []byte("data:")); ok {
		if data.Len()+len(field) > maxResponseBytes {
			return &streamError{err: errInvalidStream}
		}
		// gomutants:disable-next-line INTEGER_INCREMENT reason="after a first line of one byte the line feed parts JSON tokens that need no parting, and where it would join two tokens the event is no object either way and fails to read"
		if data.Len() > 0 {
			data.WriteByte('\n')
		}
		data.Write(bytes.TrimPrefix(field, []byte(" ")))
	}
	if len(line) == 0 || one.err != nil {
		if err := r.flush(data); err != nil {
			return err
		}
	}
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="with no error the lines below return that same nil error"
	if one.err == nil || r.isDone {
		return nil
	}
	if errors.Is(one.err, io.EOF) {
		return errStreamEnded
	}
	return one.err
}

func isWholeReply(reader *bufio.Reader) bool {
	for n := 1; ; n++ {
		peeked, err := reader.Peek(n)
		if err != nil {
			return false
		}
		switch peeked[n-1] {
		case ' ', '\t', '\r', '\n':
			continue
		case '{':
			return true
		default:
			return false
		}
	}
}

func (r *chatReader) flush(data *bytes.Buffer) error {
	if data.Len() == 0 {
		return nil
	}
	defer data.Reset()
	if data.String() == "[DONE]" {
		if r.finish == "" {
			return errStreamEnded
		}
		return nil
	}
	return r.read(data.Bytes())
}

func (r *chatReader) read(data []byte) error {
	var chunk streamChunk
	if err := json.Unmarshal(data, &chunk); err != nil {
		return err
	}
	if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
		return &streamError{err: errStreamFailure}
	}
	if len(chunk.Choices) == 0 {
		return nil
	}
	choice := chunk.Choices[0]
	if text := choice.Delta.Content; text != "" {
		if err := r.emit(&llm.ChatFrame{Event: &llm.ChatFrame_TextDelta{TextDelta: text}}); err != nil {
			return err
		}
	}
	if err := r.merge(choice.Delta.ToolCalls); err != nil {
		return err
	}
	if err := r.readMessage(choice.Message); err != nil {
		return err
	}
	if choice.FinishReason != "" {
		r.finish = choice.FinishReason
		return r.end()
	}
	return nil
}

func (r *chatReader) readMessage(message *streamedMessage) error {
	if message == nil {
		return nil
	}
	if message.Content != "" {
		if err := r.emit(&llm.ChatFrame{Event: &llm.ChatFrame_TextDelta{TextDelta: message.Content}}); err != nil {
			return err
		}
	}
	for _, call := range message.ToolCalls {
		// gomutants:disable-next-line EXPRESSION_REMOVE,ARITHMETIC_BASE,CONDITIONALS_BOUNDARY reason="a reply sent whole is at most maxResponseBytes long with its JSON around the arguments, so the arguments never reach the limit"
		if len(r.calls) >= maxStreamedCalls || r.countArguments()+len(call.Function.Arguments) > maxResponseBytes {
			return &streamError{err: errInvalidStream}
		}
		r.calls = append(r.calls, &llm.ToolCall{Id: call.ID, Name: call.Function.Name, ArgumentsJson: call.Function.Arguments})
	}
	return nil
}

func (r *chatReader) emit(frame *llm.ChatFrame) error {
	if err := r.send(frame); err != nil {
		return &sendError{err: err}
	}
	return nil
}

func (r *chatReader) merge(pieces []streamPiece) error {
	for _, piece := range pieces {
		if piece.Index < 0 || piece.Index >= maxStreamedCalls {
			return &streamError{err: errInvalidStream}
		}
		for len(r.calls) <= piece.Index {
			r.calls = append(r.calls, &llm.ToolCall{})
		}
		call := r.calls[piece.Index]
		if call.GetId() == "" {
			call.Id = piece.ID
		}
		if call.GetName() == "" {
			call.Name = piece.Function.Name
		}
		if r.countArguments()+len(piece.Function.Arguments) > maxResponseBytes {
			return &streamError{err: errInvalidStream}
		}
		call.ArgumentsJson += piece.Function.Arguments
	}
	return nil
}

func (r *chatReader) end() error {
	reason := llm.FinishReason_FINISH_REASON_STOP
	for _, call := range r.calls {
		if call.GetId() == "" && call.GetName() == "" {
			continue
		}
		if strings.TrimSpace(call.GetArgumentsJson()) == "" {
			call.ArgumentsJson = "{}"
		}
		if err := r.emit(&llm.ChatFrame{Event: &llm.ChatFrame_ToolCall{ToolCall: call}}); err != nil {
			return err
		}
		reason = llm.FinishReason_FINISH_REASON_TOOL_CALLS
	}
	switch r.finish {
	case "length":
		reason = llm.FinishReason_FINISH_REASON_LENGTH
	case "tool_calls", "function_call":
		reason = llm.FinishReason_FINISH_REASON_TOOL_CALLS
	}
	r.isDone, r.reason = true, reason
	return nil
}

type streamedMessage struct {
	Content   string `json:"content"`
	ToolCalls []struct {
		ID       string           `json:"id"`
		Function chatToolFunction `json:"function"`
	} `json:"tool_calls"`
}

func (r *chatReader) countArguments() int {
	count := 0
	for _, call := range r.calls {
		count += len(call.GetArgumentsJson())
	}
	return count
}
