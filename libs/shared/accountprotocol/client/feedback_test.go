package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type sentFeedback struct {
	message *accountv1.SendFeedbackRequest
	header  http.Header
}

type feedbackStub struct {
	sent chan sentFeedback
	fail error
}

func (s feedbackStub) SendFeedback(_ context.Context, req *connect.Request[accountv1.SendFeedbackRequest]) (*connect.Response[accountv1.SendFeedbackResponse], error) {
	s.sent <- sentFeedback{message: req.Msg, header: req.Header()}
	if s.fail != nil {
		return nil, s.fail
	}
	return connect.NewResponse(&accountv1.SendFeedbackResponse{}), nil
}

func serveFeedback(t *testing.T, fail error) (feedbackStub, *accountclient.FeedbackClient) {
	t.Helper()
	stub := feedbackStub{sent: make(chan sentFeedback, 1), fail: fail}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewFeedbackServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(accountprotocol.Version))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return stub, accountclient.NewFeedbackClient(server.URL, http.DefaultClient)
}

func TestSendFeedback_SendsEveryFieldOfTheItemWithoutASession(t *testing.T) {
	t.Parallel()
	stub, feedback := serveFeedback(t, nil)

	err := feedback.SendFeedback(t.Context(), accountclient.Feedback{
		ID: "item-1", Topic: "chat", Rating: accountv1.FeedbackRating_FEEDBACK_RATING_DOWN, Comment: "Wrong month",
		Question: "When do I sow peas?", Reply: "In August.", Model: "model-a", Platform: "android", AppVersion: "1.2.3",
		Conversation: "You: When do I sow peas?",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := <-stub.sent
	want := &accountv1.SendFeedbackRequest{
		Id: "item-1", Topic: "chat", Rating: accountv1.FeedbackRating_FEEDBACK_RATING_DOWN, Comment: "Wrong month",
		Question: "When do I sow peas?", Reply: "In August.", Model: "model-a", Platform: "android", AppVersion: "1.2.3",
		Conversation: "You: When do I sow peas?",
	}
	if !proto.Equal(got.message, want) {
		t.Errorf("the server got %v, want %v", got.message, want)
	}
	if bearer := got.header.Get("Authorization"); bearer != "" {
		t.Errorf("the request carries the bearer %q, want none", bearer)
	}
}

func TestSendFeedback_ReadsTheWaitOfALimit(t *testing.T) {
	t.Parallel()
	refusal := connect.NewError(connect.CodeResourceExhausted, errors.New("too many items"))
	detail, err := connect.NewErrorDetail(&accountv1.RateLimited{RetryAfterSeconds: 90})
	if err != nil {
		t.Fatal(err)
	}
	refusal.AddDetail(detail)
	_, feedback := serveFeedback(t, refusal)

	err = feedback.SendFeedback(t.Context(), accountclient.Feedback{ID: "item-1", Topic: "chat"})

	limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](err)
	if !isLimited || limited.RetryAfter != 90*time.Second {
		t.Errorf("SendFeedback = %v, want a limit of 90 seconds", err)
	}
}
