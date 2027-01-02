package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

// Feedback is one item of feedback. ID names it on every retry. Conversation is empty unless the person added it.
type Feedback struct {
	ID           string
	Topic        string
	Rating       accountv1.FeedbackRating
	Comment      string
	Question     string
	Reply        string
	Model        string
	Platform     string
	AppVersion   string
	Conversation string
}

// FeedbackClient sends feedback to one server. The service needs no session, and the client sends none.
type FeedbackClient struct {
	rpc accountv1connect.FeedbackServiceClient
}

// NewFeedbackClient returns the client of the feedback service at address, which need not be the address of the account server.
func NewFeedbackClient(address string, httpClient *http.Client) *FeedbackClient {
	options := connect.WithInterceptors(accountprotocol.NewVersionInterceptor())
	return &FeedbackClient{rpc: accountv1connect.NewFeedbackServiceClient(httpClient, address, options)}
}

// SendFeedback stores the item. A repeat of its ID stores nothing. The errors are those of accountprotocol.ReadError.
func (c *FeedbackClient) SendFeedback(ctx context.Context, item Feedback) error {
	_, err := c.rpc.SendFeedback(ctx, connect.NewRequest(&accountv1.SendFeedbackRequest{
		Id: item.ID, Topic: item.Topic, Rating: item.Rating, Comment: item.Comment, Question: item.Question, Reply: item.Reply,
		Model: item.Model, Platform: item.Platform, AppVersion: item.AppVersion, Conversation: item.Conversation,
	}))
	return accountprotocol.ReadError(err)
}
