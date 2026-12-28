// Package reviewwire converts what the review window asks and is answered with, between the
// schema and the types of the use cases.
package reviewwire

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/neighborhood"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/reloads"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/vaultcount"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/apierror"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/presetwire"
)

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(review.TimestampLayout)
}

// NewVaultHeader is a vault named with no count.
func NewVaultHeader(v domain.Vault) *api.VaultCardsDue {
	return &api.VaultCardsDue{
		ID: string(v.ID), Name: v.Name, Path: v.Path,
		ReviewCards: 0, Due: 0, New: 0, Decks: nil, Presets: nil, Unread: "", IsIndexing: false,
	}
}

func getUnreadKey(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, vaultcount.ErrIndexFailed):
		return "review.notIndexed"
	case errors.Is(err, flashcards.ErrNotCarried):
		return "error.vaultNotIndexed"
	}
	return "review.notCounted"
}

// NewVaultCardsDue is the count of a vault. The title gives the name of a preset by its path.
func NewVaultCardsDue(counted vaultcount.Result, title func(path string) string) *api.VaultCardsDue {
	one := NewVaultHeader(counted.Vault)
	one.IsIndexing = counted.IsIndexing
	one.Unread = getUnreadKey(counted.Failure)
	if counted.IsIndexing || counted.Failure != nil {
		return one
	}
	counts := counted.Counts
	one.ReviewCards = checkedint.ClampInt32(counts.ReviewCards)
	one.Due = checkedint.ClampInt32(counts.Due)
	one.New = checkedint.ClampInt32(counts.New)
	for _, deck := range counts.Decks {
		one.Decks = append(one.Decks, &api.DeckCardsDue{
			Deck:        deck.Deck,
			ReviewCards: checkedint.ClampInt32(deck.ReviewCards),
			Due:         checkedint.ClampInt32(deck.Due),
			New:         checkedint.ClampInt32(deck.New),
			Reviewed:    checkedint.ClampInt32(deck.Answered),
			Learned:     checkedint.ClampInt32(deck.Learned),
			Unbegun:     checkedint.ClampInt32(deck.Unbegun),
		})
	}
	for _, preset := range counts.Presets {
		one.Presets = append(one.Presets, &api.PresetCardsDue{
			Preset:          preset.Preset,
			Title:           title(preset.Preset),
			Decks:           checkedint.ClampInt32(preset.Decks),
			Cards:           checkedint.ClampInt32(preset.Cards),
			PendingReviews:  checkedint.ClampInt32(preset.Due),
			PendingNew:      checkedint.ClampInt32(preset.New),
			Reviewed:        checkedint.ClampInt32(preset.Answered),
			ReviewedNew:     checkedint.ClampInt32(preset.ReviewedNew),
			ReviewedReviews: checkedint.ClampInt32(preset.ReviewedReviews),
			DurationMs:      preset.Took.Milliseconds(),
			New:             checkedint.ClampInt32(preset.Budget.New),
			Reviews:         checkedint.ClampInt32(preset.Budget.Reviews),
			Minutes:         preset.Budget.Minutes,
			ClosesNew:       string(preset.Limits.New),
			ClosesReviews:   string(preset.Limits.Reviews),
			ClosesMinutes:   string(preset.Limits.Minutes),
			ClosesBacklog:   string(preset.Limits.Backlog),
			StopsOn:         presetwire.ConvertStopReasonToWire(preset.Stops),
		})
	}
	return one
}

// NewScope is the cards a session is asked over.
func NewScope(req *api.StartSessionRequest) flashcards.Scope {
	scope := flashcards.Scope{Deck: req.Deck, Preset: "", IsNamed: req.Preset != nil}
	if req.Preset != nil {
		scope.Preset = *req.Preset
	}
	return scope
}

// NewSessionError is why a session could not be opened, as an API error.
func NewSessionError(err error) error {
	switch {
	case errors.Is(err, flashcards.ErrBothNamed):
		return apierror.NewError(server.CodeInvalidArgument, err)
	case errors.Is(err, flashcards.ErrNotCarried):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.vaultNotIndexed")
	case errors.Is(err, flashcards.ErrNoScheduledDeck):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.noScheduledDeck")
	case errors.Is(err, flashcards.ErrPresetPaused):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.presetPaused")
	case errors.Is(err, flashcards.ErrBudgetSpent):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.budgetSpent")
	case errors.Is(err, flashcards.ErrNoCardsDue):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.noCardsDue")
	}
	return apierror.NewError(server.CodeInternal, err)
}

// NewSessionResponse is the cards of a session, in the order they are asked, and the run their answers go to.
func NewSessionResponse(run string, session flashcards.SessionResult) *api.StartSessionResponse {
	out := &api.StartSessionResponse{
		Run:       run,
		Cards:     make([]*api.SessionCard, 0, len(session.Queue)),
		Unwritten: session.Unwritten,
		Skipped:   checkedint.ClampInt32(session.Skipped),
	}
	for _, one := range session.Queue {
		out.Cards = append(out.Cards, newSessionCard(one))
	}
	return out
}

func newSessionCard(one flashcards.QueuedReviewCard) *api.SessionCard {
	front, back := one.Lay()
	return &api.SessionCard{
		Deck:      one.Deck,
		Section:   one.Section,
		CardID:    one.ID.Card,
		Template:  one.ID.Template,
		Heading:   one.Heading,
		Front:     front,
		Back:      back,
		IsNew:     one.Schedule.IsNew(),
		Due:       formatTime(one.Schedule.Due),
		Intervals: newIntervals(one.Ahead),
	}
}

func newIntervals(ahead map[review.Rating]time.Duration) *api.Intervals {
	if ahead == nil {
		return nil
	}
	return &api.Intervals{
		Again: int64(ahead[review.Again].Seconds()),
		Hard:  int64(ahead[review.Hard].Seconds()),
		Good:  int64(ahead[review.Good].Seconds()),
		Easy:  int64(ahead[review.Easy].Seconds()),
	}
}

// ParseRating is the rating an answer names, and zero for one it does not.
func ParseRating(r api.Rating) review.Rating {
	switch r {
	case api.RatingAgain:
		return review.Again
	case api.RatingHard:
		return review.Hard
	case api.RatingGood:
		return review.Good
	case api.RatingEasy:
		return review.Easy
	case api.RatingUnspecified:
		return 0
	default:
		return 0
	}
}

// NewRecordError is why an answer could not be written down, as an API error.
func NewRecordError(err error) error {
	if errors.Is(err, flashcards.ErrNoRun) {
		return NewRunError(err)
	}
	if errors.Is(err, flashcards.ErrNoRating) {
		return apierror.NewError(server.CodeInvalidArgument, err)
	}
	return apierror.NewError(server.CodeInternal, err)
}

// NewUndoError is why an answer could not be taken back, as an API error.
func NewUndoError(err error) error {
	if errors.Is(err, flashcards.ErrNoRun) {
		return NewRunError(err)
	}
	if errors.Is(err, flashcards.ErrNoAnswer) {
		return apierror.NewError(server.CodeInvalidArgument, err)
	}
	return apierror.NewError(server.CodeInternal, err)
}

// NewDaysResponse is how much of a vault was answered on each day it was reviewed, oldest first.
func NewDaysResponse(response flashcards.ReviewCounts, err error) (*api.ListReviewDaysResponse, error) {
	if err != nil {
		return nil, apierror.NewInternal(err)
	}
	days := make([]*api.ReviewDay, 0, len(response.Days))
	for day, one := range response.Days {
		came := response.Retained[day]
		days = append(days, &api.ReviewDay{
			Day:      day,
			Reviewed: checkedint.ClampInt32(one.Answered),
			Again:    checkedint.ClampInt32(one.Again),
			Hard:     checkedint.ClampInt32(one.Hard),
			Good:     checkedint.ClampInt32(one.Good),
			Easy:     checkedint.ClampInt32(one.Easy),
			Tested:   checkedint.ClampInt32(came.Tested),
			Recalled: checkedint.ClampInt32(came.Recalled),
		})
	}
	due := make([]*api.ReviewDay, 0, len(response.Due))
	for day, falls := range response.Due {
		due = append(due, &api.ReviewDay{
			Day: day, Reviewed: checkedint.ClampInt32(falls), Again: 0, Hard: 0, Good: 0, Easy: 0, Tested: 0, Recalled: 0,
		})
	}
	return &api.ListReviewDaysResponse{
		Days:     sortReviewDays(days),
		Due:      sortReviewDays(due),
		Streak:   checkedint.ClampInt32(response.Streak),
		Reviewed: checkedint.ClampInt32(response.Answered),
	}, nil
}

func sortReviewDays(days []*api.ReviewDay) []*api.ReviewDay {
	slices.SortFunc(days, func(one, other *api.ReviewDay) int {
		return cmp.Compare(one.Day, other.Day)
	})
	return days
}

// NewNeighborhoodResponse is what a deck is linked to.
func NewNeighborhoodResponse(joined neighborhood.Neighborhood, err error) (*api.GetDeckNeighborhoodResponse, error) {
	if err != nil {
		return nil, apierror.NewInternal(err)
	}
	out := &api.GetDeckNeighborhoodResponse{
		Notes:  make([]*api.DeckNeighbor, 0, len(joined.Notes)),
		Unread: checkedint.ClampInt32(joined.Unread),
	}
	for _, one := range joined.Notes {
		next := &api.DeckNeighbor{
			Address:     one.Written,
			Path:        one.Path,
			Title:       one.Title,
			Body:        one.Body,
			Label:       one.Label,
			IsPointedAt: !one.IsBacklink,
			IsAmbiguous: one.IsAmbiguous,
			Error:       api.ErrorCodeUnspecified,
		}
		if reason, ok := apierror.ConvertOutcome(one.Outcome); ok {
			next.Error = reason
		}
		out.Notes = append(out.Notes, next)
	}
	return out, nil
}

// NewWatchError is the end of a watch as an API error: a failure to follow the changes is
// unavailable, and a listener that has gone is returned as it came.
func NewWatchError(err error) error {
	if down, ok := errors.AsType[*reloads.UnavailableError](err); ok {
		return apierror.NewError(server.CodeUnavailable, down.Err)
	}
	return err
}

// NewRunError is a run that is not the one open on the vault, as an API error.
func NewRunError(err error) error { return apierror.NewError(server.CodeNotFound, err) }

// NewVaultsResponse is the vaults of the installation, named and not yet counted, and the day the
// counts to come stand in, which is the day a goal is weighed against.
func NewVaultsResponse(vaults []domain.Vault, day string) *api.WatchCardsDueResponse {
	items := make([]*api.VaultCardsDue, 0, len(vaults))
	for _, one := range vaults {
		items = append(items, NewVaultHeader(one))
	}
	return &api.WatchCardsDueResponse{Vaults: items, Day: day, Counted: nil}
}

// NewCountedResponse is the count of one vault as the stream of counts sends it. The title gives
// the name of a preset by its path.
func NewCountedResponse(ctx context.Context, counted vaultcount.Result, title func(path string) string) *api.WatchCardsDueResponse {
	if counted.Failure != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "count the cards of the vault", "vault", counted.Vault.ID, "error", counted.Failure)
	}
	return &api.WatchCardsDueResponse{Vaults: nil, Day: "", Counted: NewVaultCardsDue(counted, title)}
}
