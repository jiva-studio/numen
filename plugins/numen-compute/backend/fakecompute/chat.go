package fakecompute

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

const (
	// ChatPath is the OpenAI-compatible chat completions endpoint the fake answers, relative to URL.
	ChatPath = "/v1/chat/completions"
	// ModelsPath is the OpenAI-compatible list of models the fake answers, relative to URL.
	ModelsPath = "/v1/models"
	// ChatModel is the one chat model the fake offers until SetChatModels changes the list.
	ChatModel = "fakecompute-chat"
	// FreeChatModel is the chat model the Compute server marks free by default, as its NUMEN_COMPUTE_FREE_CHAT_MODELS sets it.
	FreeChatModel = "google/gemini-3.1-flash-lite"
	// ModelNotInPlan is the code of a 403 for a model the plan of the account does not include.
	ModelNotInPlan = "MODEL_NOT_IN_PLAN"
)

// ChatModelInfo is a chat model the fake lists: its id, its name and whether the list marks it free.
type ChatModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Free bool   `json:"free"`
}

// ToolCall is a call of a tool a reply of the fake makes.
type ToolCall struct {
	Name      string
	Arguments string
}

// Reply is what the fake answers one chat request with: its text, streamed word by word, or the tool calls it makes, or a 403
// with the ForbiddenCode where that is set.
type Reply struct {
	Text          string
	ToolCalls     []ToolCall
	ForbiddenCode string
}

// ChatMessage is a message of a chat request: who wrote it and its text.
type ChatMessage struct {
	Role    string  `json:"role"`
	Content *string `json:"content"`
}

// ChatRequest is a request of the chat completions endpoint: its fields and, in Body, the bytes it came as.
type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Body     []byte        `json:"-"`
}

// SetChatModels sets the list of models the fake answers, in order.
func (s *Server) SetChatModels(models ...ChatModelInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chatModels = slices.Clone(models)
}

// SetReplies sets what the fake answers the next chat requests with, one for each request in order. Once they
// are used up, a request is answered with a reply that names the model and repeats the last message.
func (s *Server) SetReplies(replies ...Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replies = slices.Clone(replies)
}

// ListChatRequests returns the chat requests that were not answered 401, in order.
func (s *Server) ListChatRequests() []ChatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.chats)
}

// CountModelLists returns how many requests for the list of models the fake received.
func (s *Server) CountModelLists() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modelLists
}

func (s *Server) serveModels(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modelLists++
	if s.takeUnauthorizedLocked(r) {
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": s.chatModels})
}

func (s *Server) serveChat(w http.ResponseWriter, r *http.Request) {
	reply, isTaken := s.takeChat(w, r)
	if !isTaken {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	// gomutants:disable-next-line STATEMENT_REMOVE reason="the first write of the body sends status 200 where none was written, so writing it first changes nothing"
	w.WriteHeader(http.StatusOK)
	for i, word := range strings.SplitAfter(reply.Text, " ") {
		if word != "" {
			writeDelta(w, map[string]any{"content": word}, "")
		}
		if i == 0 {
			flush(w)
		}
	}
	finish := "stop"
	for i, call := range reply.ToolCalls {
		finish = "tool_calls"
		writeDelta(w, map[string]any{"tool_calls": []any{map[string]any{
			"index": i, "id": fmt.Sprintf("call-%d", i+1), "type": "function",
			"function": map[string]any{"name": call.Name, "arguments": call.Arguments},
		}}}, "")
	}
	writeDelta(w, map[string]any{}, finish)
	// gomutants:disable-next-line BRANCH_IF reason="after a failed write the flush has nothing to send, so going on to it changes nothing"
	if _, err := io.WriteString(w, "data: [DONE]\n\n"); err != nil {
		return
	}
	flush(w)
}

func (s *Server) takeChat(w http.ResponseWriter, r *http.Request) (Reply, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.takeUnauthorizedLocked(r) {
		writeError(w, http.StatusUnauthorized, "no live session")
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil, ForbiddenCode: ""}, false
	}
	body, err := io.ReadAll(r.Body)
	var request ChatRequest
	if err != nil || json.Unmarshal(body, &request) != nil || request.Model == "" || len(request.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "the model or the messages are missing")
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil, ForbiddenCode: ""}, false
	}
	request.Body = body
	s.chats = append(s.chats, request)
	if s.limitCode != "" {
		writeLimit(w, s.limitCode)
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil, ForbiddenCode: ""}, false
	}
	if len(s.replies) > 0 {
		reply := s.replies[0]
		s.replies = s.replies[1:]
		if reply.ForbiddenCode != "" {
			writeJSON(w, http.StatusForbidden, map[string]any{errorField: newError(reply.ForbiddenCode, "the model is not in the plan of the account")})
			// gomutants:disable-next-line RETURN_ZERO reason="the caller reads no reply of a request that is answered already"
			return reply, false
		}
		return reply, true
	}
	last := request.Messages[len(request.Messages)-1].Content
	text := ""
	if last != nil {
		text = *last
	}
	return Reply{Text: request.Model + " heard: " + text, ToolCalls: nil, ForbiddenCode: ""}, true
}

func writeDelta(w http.ResponseWriter, delta map[string]any, finish string) {
	choice := map[string]any{"index": 0, "delta": delta}
	if finish != "" {
		choice["finish_reason"] = finish
	}
	writeEvent(w, map[string]any{"choices": []any{choice}})
}

func writeEvent(w http.ResponseWriter, chunk map[string]any) {
	data, err := json.Marshal(chunk)
	// gomutants:disable-next-line BRANCH_IF reason="the chunk holds only strings, numbers, booleans, maps and slices, which json.Marshal never fails on"
	if err != nil {
		return
	}
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return
	}
}

func flush(w http.ResponseWriter) {
	if flusher, isFlusher := w.(http.Flusher); isFlusher {
		flusher.Flush()
	}
}
