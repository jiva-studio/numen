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
	// FreeChatModel is the chat model the Compute server lets an account without a plan use by default, as its
	// NUMEN_COMPUTE_FREE_CHAT_MODELS sets it.
	FreeChatModel = "google/gemini-3.1-flash-lite"
)

// ChatModelInfo is a chat model the fake offers: its id, its name and whether an account without a plan may use it.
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

// Reply is one turn the fake answers a chat request with: its text, streamed word by word, or the tool calls it
// makes.
type Reply struct {
	Text      string
	ToolCalls []ToolCall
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

// SetChatModels sets the chat models the fake offers, in order: the public list it answers a request without a bearer.
func (s *Server) SetChatModels(models ...ChatModelInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chatModels = slices.Clone(models)
}

// SetAccountModels sets the chat models the account of the session may use, in order, which the fake answers a request
// with the accepted bearer. Until it is called that is the public list.
func (s *Server) SetAccountModels(models ...ChatModelInfo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accountModels = slices.Clone(models)
}

// SetAccountWithoutPlan makes the account of the session one without a plan: as the Compute server does, a chat request
// that names a model the public list does not mark free is refused with 403 MODEL_NOT_IN_PLAN.
func (s *Server) SetAccountWithoutPlan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isWithoutPlan = true
}

// SetReplies sets the turns the fake answers the next chat requests with, one for each request in order. Once they
// are used up, a request is answered with a reply that names the model and repeats the last message.
func (s *Server) SetReplies(replies ...Reply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replies = slices.Clone(replies)
}

// ListChatRequests returns the chat requests that carried the accepted bearer, in order.
func (s *Server) ListChatRequests() []ChatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.chats)
}

// CountModelLists returns how many requests for the list of models the fake received, with or without a bearer.
func (s *Server) CountModelLists() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modelLists
}

func (s *Server) serveModels(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modelLists++
	bearer := r.Header.Get("Authorization")
	if bearer != "" && bearer != "Bearer "+s.token {
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	models := s.chatModels
	if bearer != "" && s.accountModels != nil {
		models = s.accountModels
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": models})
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
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		writeError(w, http.StatusUnauthorized, "no live session")
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil}, false
	}
	body, err := io.ReadAll(r.Body)
	var request ChatRequest
	if err != nil || json.Unmarshal(body, &request) != nil || request.Model == "" || len(request.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "the model or the messages are missing")
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil}, false
	}
	request.Body = body
	s.chats = append(s.chats, request)
	if s.isWithoutPlan && !s.isFreeLocked(request.Model) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			errorField: newError("MODEL_NOT_IN_PLAN", "the model is not in the plan of the account"),
		})
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil}, false
	}
	if s.used >= s.limit {
		writeLimit(w, s.limitCode)
		// gomutants:disable-next-line RETURN_ZERO reason="the literal is the zero value of Reply, so returning a new zero Reply returns the same"
		return Reply{Text: "", ToolCalls: nil}, false
	}
	s.used++
	if len(s.replies) > 0 {
		reply := s.replies[0]
		s.replies = s.replies[1:]
		return reply, true
	}
	last := request.Messages[len(request.Messages)-1].Content
	text := ""
	if last != nil {
		text = *last
	}
	return Reply{Text: request.Model + " heard: " + text, ToolCalls: nil}, true
}

func (s *Server) isFreeLocked(model string) bool {
	return slices.ContainsFunc(s.chatModels, func(one ChatModelInfo) bool { return one.ID == model && one.Free })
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
