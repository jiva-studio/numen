// Package feedbackwire answers the method that sends the feedback of a person.
package feedbackwire

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/feedback"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Feedback answers the method over the feedback service.
type Feedback struct {
	server ports.FeedbackServer
}

// New returns the method over the feedback service.
func New(server ports.FeedbackServer) *Feedback { return &Feedback{server: server} }

// SendFeedback sends the item. It reads no identity and creates none.
func (f *Feedback) SendFeedback(ctx context.Context, request api.SendFeedbackRequest) (api.SendFeedbackResponse, error) {
	return api.SendFeedbackResponse{}, f.server.SendFeedback(ctx, feedback.Item{
		ID: request.ID, Topic: request.Topic, Rating: getDomainRating(request.Rating), Comment: request.Comment, Question: request.Question, Reply: request.Reply,
		Model: request.Model, Platform: request.Platform, AppVersion: request.AppVersion, Conversation: request.Conversation,
	})
}

func getDomainRating(rating api.FeedbackRating) feedback.Rating {
	switch rating {
	case api.FeedbackRatingUp:
		return feedback.RatingUp
	case api.FeedbackRatingDown:
		return feedback.RatingDown
	}
	return feedback.RatingNone
}
