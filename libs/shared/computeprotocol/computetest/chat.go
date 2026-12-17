package computetest

import (
	"context"
	"errors"
	"slices"
	"strings"

	"connectrpc.com/connect"

	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

// ModelName is the name ListModels gives Model.
const ModelName = "Compute test"

// SetChatReply sets the text pieces and tool calls Chat answers every turn with, before its finish.
func (s *Server) SetChatReply(responses ...*computev1.ChatResponse) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reply = responses
}

type chatService struct {
	computev1connect.UnimplementedChatServiceHandler

	server *Server
}

func (h chatService) Chat(_ context.Context, req *connect.Request[computev1.ChatRequest], stream *connect.ServerStream[computev1.ChatResponse]) error {
	s := h.server
	if err := s.authenticate(req.Header()); err != nil {
		return err
	}
	if model := req.Msg.GetModel(); model != "" && model != Model {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("the model is not offered"))
	}
	s.mu.Lock()
	responses, err := s.answerChat(req.Msg)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	for _, response := range responses {
		if err := stream.Send(response); err != nil {
			return err
		}
	}
	return nil
}

// answerChat counts the words of the conversation and of the reply as tokens and returns the reply with its finish.
func (s *Server) answerChat(req *computev1.ChatRequest) ([]*computev1.ChatResponse, error) {
	if s.chats[req.GetRequestId()] {
		return nil, connect.NewError(connect.CodeAlreadyExists, errors.New("the turn of this request has run"))
	}
	finish := &computev1.ChatFinish{Reason: computev1.FinishReason_FINISH_REASON_STOP}
	for _, message := range req.GetMessages() {
		finish.UsedTokens += uint64(len(strings.Fields(message.GetText())))
	}
	for _, response := range s.reply {
		finish.UsedTokens += uint64(len(strings.Fields(response.GetTextDelta())))
		if response.GetToolCall() != nil {
			finish.Reason = computev1.FinishReason_FINISH_REASON_TOOL_CALLS
		}
	}
	if err := s.addUsage(computev1.Metric_METRIC_CHAT_TOKENS, finish.UsedTokens); err != nil {
		return nil, err
	}
	if req.GetRequestId() != "" {
		s.chats[req.GetRequestId()] = true
	}
	return append(slices.Clone(s.reply), &computev1.ChatResponse{Event: &computev1.ChatResponse_Finish{Finish: finish}}), nil
}

func (h chatService) ListModels(_ context.Context, req *connect.Request[computev1.ListModelsRequest]) (*connect.Response[computev1.ListModelsResponse], error) {
	if err := h.server.authenticate(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&computev1.ListModelsResponse{
		Models:       []*computev1.ChatModel{{Id: Model, Name: ModelName}},
		DefaultModel: Model,
	}), nil
}
