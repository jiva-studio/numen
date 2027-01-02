package server

import (
	"context"
	"errors"

	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/feedback"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

// Feedback sends feedback to the feedback service. It needs no session.
type Feedback struct{ server *Server }

// NewFeedback returns the feedback service at the address of server.
func NewFeedback(server *Server) *Feedback { return &Feedback{server: server} }

// SendFeedback stores the item once, however often it is sent. A server that is busy, slow or takes no more items gives feedback.ErrNotTaken.
func (f *Feedback) SendFeedback(ctx context.Context, item feedback.Item) error {
	address, err := f.server.getAddress()
	if err != nil {
		return err
	}
	err = readError(accountclient.NewFeedbackClient(address, f.server.getRPC()).SendFeedback(ctx, accountclient.Feedback{
		ID: item.ID, Topic: item.Topic, Rating: getWireRating(item.Rating), Comment: item.Comment, Question: item.Question, Reply: item.Reply,
		Model: item.Model, Platform: item.Platform, AppVersion: item.AppVersion, Conversation: item.Conversation,
	}))
	if errors.Is(err, session.ErrRateLimited) || errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(feedback.ErrNotTaken, err)
	}
	return err
}

func getWireRating(rating feedback.Rating) accountv1.FeedbackRating {
	switch rating {
	case feedback.RatingUp:
		return accountv1.FeedbackRating_FEEDBACK_RATING_UP
	case feedback.RatingDown:
		return accountv1.FeedbackRating_FEEDBACK_RATING_DOWN
	case feedback.RatingNone:
	}
	return accountv1.FeedbackRating_FEEDBACK_RATING_UNSPECIFIED
}
