package flashcards

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// keptVersion is the shape of the cache file. A cache of another shape is
// thrown away and worked out again, which costs a replay and nothing else.
const keptVersion = 2

// Schedules is where the answers have left every review card of one vault.
// What is kept between launches is a cache listing the runs it was worked out from. A cache
// filled from every run the vault now holds, by this scheduler, is used as it is. Anything else
// is the whole history read again: a run arriving from another machine can hold answers older
// than ones counted, and a schedule depends on the order of the answers.
type Schedules struct {
	logs         ports.LogStores
	format       ports.SchedulesFormat
	Cache        ports.ScheduleStore
	Report       func(what string, err error)
	scheduler    review.Scheduler
	day          review.Day
	reviewCards  reviewCardSource
	presets      OpenPresetReads
	GetScheduler func(retention float64) review.Scheduler
}

// OpenPresetReads opens runs of reads over the presets each deck of a vault is scheduled by.
type OpenPresetReads interface {
	Execute() ports.PresetReads
}

// reviewCardSource lists the review cards of a vault, and refuses a vault the index does not carry
// with ErrNotCarried.
type reviewCardSource interface {
	Execute(ctx context.Context, v domain.Vault) ([]ReviewCard, error)
}

// NewSchedules is what a vault's cards are placed through: where its answers
// are kept, the scheduler that places a card, where one day of review gives way
// to the next, and the review cards and presets that say which share of the cards
// each card is worked out at.
func NewSchedules(
	logs ports.LogStores,
	format ports.SchedulesFormat,
	scheduler review.Scheduler,
	day review.Day,
	reviewCards reviewCardSource,
	presets OpenPresetReads,
) Schedules {
	return Schedules{
		logs: logs, format: format, Cache: nil, Report: nil, scheduler: scheduler,
		day: day, reviewCards: reviewCards, presets: presets, GetScheduler: nil,
	}
}

func (u Schedules) getAssigner() assigner {
	return assigner{scheduler: u.scheduler, day: u.day, getAt: u.GetScheduler}
}

func (u Schedules) readLog(ctx context.Context, v domain.Vault) (ReviewLog, error) {
	return Log{Stores: u.logs, Entropy: nil, Format: u.format}.Read(ctx, v)
}

// assignment is the scheduler each review card is computed by, and the mark that
// identifies that assignment.
//
// The mark identifies a stale cache. A changed target, a deck pointed at another
// preset, a card moved between decks and a preset that places its cards
// differently all change the mark, and the whole cache is discarded: a schedule
// depends on every preceding answer, so nothing computed under the old assignment
// can be reused.
type assignment struct {
	policy review.Assignment
	mark   string
}

// assigner works out the assignment of a vault: scheduler places a card no preset names, getAt gives
// the scheduler of a preset's retention target, and day is part of the mark.
type assigner struct {
	scheduler review.Scheduler
	day       review.Day
	getAt     func(retention float64) review.Scheduler
}

func (u assigner) createPlainAssignment() assignment {
	return assignment{
		policy: review.ScheduleBy(u.scheduler),
		mark:   getMark([]string{u.scheduler.GetName(), u.getDayStartMark(), review.NewDefaultPreset().GetPlacing()}),
	}
}

func (u assigner) getDayStartMark() string {
	return "day\t" + u.day.GetMark()
}

func (u Schedules) getAssignment(ctx context.Context, v domain.Vault) (assignment, error) {
	asks := u.getAssigner()
	reads := u.presets.Execute()
	if !reads.HasLinks() {
		return asks.createPlainAssignment(), nil
	}
	reviewCards, err := u.reviewCards.Execute(ctx, v)
	if errors.Is(err, ErrNotCarried) {
		return asks.createPlainAssignment(), nil
	}
	if err != nil {
		return assignment{}, err
	}
	return asks.getAssignmentFrom(ctx, v, reads, reviewCards)
}

func (u assigner) getAssignmentFrom(
	ctx context.Context, v domain.Vault, reads ports.PresetReads, reviewCards []ReviewCard,
) (assignment, error) {
	out := u.createPlainAssignment()
	if reads == nil || !reads.HasLinks() {
		return out, nil
	}

	delta := make(map[string]review.SchedulingPolicy)
	underMap := make(map[review.CardID]review.SchedulingPolicy, len(reviewCards))
	request := make(map[string]string, len(reviewCards))
	for _, one := range reviewCards {
		path, recognized := request[one.Deck]
		if !recognized {
			p, err := reads.GetForDeck(ctx, v, one.Deck)
			if err != nil {
				return assignment{}, err
			}
			path = p.Path
			request[one.Deck] = path
			if _, target := delta[path]; !target {
				delta[path] = review.SchedulingPolicy{By: u.getScheduler(p.Settings.Retention), Preset: p.Settings}
			}
		}
		underMap[one.ID] = delta[path]
	}

	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="Slice capacity preallocation does not affect the computed mark digest."
	marks := make([]string, 0, len(underMap)+2)
	marks = append(marks, u.scheduler.GetName(), u.getDayStartMark())
	for reviewCard, one := range underMap {
		marks = append(marks, reviewCard.Card+"\t"+reviewCard.Template+"\t"+one.By.GetName()+"\t"+one.Preset.GetPlacing())
	}
	out.mark = getMark(marks)
	out.policy = func(reviewCard review.CardID) review.SchedulingPolicy {
		if one, targetVal := underMap[reviewCard]; targetVal {
			return one
		}
		return review.SchedulingPolicy{By: u.scheduler, Preset: review.NewDefaultPreset()}
	}
	return out, nil
}

func getMark(lines []string) string {
	slices.Sort(lines)
	sum := sha256.New()
	for _, one := range lines {
		sum.Write([]byte(one))
		sum.Write([]byte{'\n'})
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (u assigner) getScheduler(retention float64) review.Scheduler {
	if u.getAt != nil {
		return u.getAt(retention)
	}
	return review.NewFSRSAt(retention)
}

// Execute is every review card the vault's answers name, and where they leave it.
func (u Schedules) Execute(
	ctx context.Context, v domain.Vault,
) (map[review.CardID]review.Schedule, error) {
	// The listing comes first, and the files are read only when the cache does
	// not answer: reading the folder is what a launch does anyway, and reading
	// every answer in it is what the cache is for.
	files, err := Log{Stores: u.logs, Entropy: nil, Format: u.format}.GetLogFiles(ctx, v)
	if err != nil {
		return nil, err
	}
	asks, err := u.getAssignment(ctx, v)
	if err != nil {
		return nil, err
	}
	if out, ok := u.readRememberedRuns(ctx, v, files, asks.mark); ok {
		return out, nil
	}

	target, err := u.readLog(ctx, v)
	if err != nil {
		return nil, err
	}
	return u.replayAndRemember(ctx, v, target, asks), nil
}

// GetFromLog returns the schedule of every review card from a log that has
// already been read. A caller that holds the answers does not read them again.
func (u Schedules) GetFromLog(
	ctx context.Context, v domain.Vault, log ReviewLog,
) (map[review.CardID]review.Schedule, error) {
	asks, err := u.getAssignment(ctx, v)
	if err != nil {
		return nil, err
	}
	return u.getSchedulesCached(ctx, v, log, asks), nil
}

func (u Schedules) getSchedules(target ReviewLog, asks assignment) map[review.CardID]review.Schedule {
	return replaySchedules(u.day, target, asks)
}

func (u Schedules) getSchedulesCached(
	ctx context.Context, v domain.Vault, target ReviewLog, asks assignment,
) map[review.CardID]review.Schedule {
	if out, ok := u.readRememberedRuns(ctx, v, target.Files, asks.mark); ok {
		return out
	}
	return u.replayAndRemember(ctx, v, target, asks)
}

func (u Schedules) replayAndRemember(
	ctx context.Context, v domain.Vault, target ReviewLog, asks assignment,
) map[review.CardID]review.Schedule {
	out := replaySchedules(u.day, target, asks)
	u.remember(ctx, v, target.Files, asks.mark, out)
	return out
}

func replaySchedules(
	d review.Day, target ReviewLog, asks assignment,
) map[review.CardID]review.Schedule {
	return target.GetHistory().Replay(d, asks.policy)
}

func (u Schedules) readRememberedRuns(
	ctx context.Context, v domain.Vault, files []ports.Entry, mark string,
) (map[review.CardID]review.Schedule, bool) {
	if u.Cache == nil {
		return nil, false
	}
	raw, err := u.Cache.Read(ctx, v.ID)
	if err != nil {
		return nil, false
	}
	was, err := u.format.DecodeSchedules(raw)
	if err != nil {
		return nil, false
	}
	if was.V != keptVersion || was.By != mark || !read(was.Files, files) {
		return nil, false
	}

	out := make(map[review.CardID]review.Schedule, len(was.ReviewCards))
	for _, s := range was.ReviewCards {
		due, err := review.ParseTimestamp(s.Due)
		if err != nil {
			return nil, false
		}
		last, err := review.ParseTimestamp(s.Last)
		if err != nil {
			return nil, false
		}
		out[review.CardID{Card: s.Card, Template: s.Template}] = review.Schedule{
			Due: due, Last: last, Reps: s.Reps, Lapses: s.Lapses,
			Stability: s.Stability, Difficulty: s.Difficulty, Phase: s.Phase,
		}
	}
	return out, true
}

func read(was []review.FileCache, files []ports.Entry) bool {
	if len(was) != len(files) {
		return false
	}
	for item, one := range was {
		if one.Name != files[item].Run || one.Size != files[item].Size {
			return false
		}
	}
	return true
}

func (u Schedules) remember(
	ctx context.Context, v domain.Vault, files []ports.Entry, mark string,
	out map[review.CardID]review.Schedule,
) {
	if u.Cache == nil {
		return
	}
	now := review.SchedulesCache{V: keptVersion, By: mark, Files: nil, ReviewCards: nil}
	for _, one := range files {
		now.Files = append(now.Files, review.FileCache{Name: one.Run, Size: one.Size})
	}
	for on, s := range out {
		now.ReviewCards = append(now.ReviewCards, review.ScheduleCache{
			Card: on.Card, Template: on.Template,
			Due:  s.Due.UTC().Format(review.TimestampLayout),
			Last: s.Last.UTC().Format(review.TimestampLayout),
			Reps: s.Reps, Lapses: s.Lapses,
			Stability: s.Stability, Difficulty: s.Difficulty, Phase: s.Phase,
		})
	}
	slices.SortFunc(now.ReviewCards, func(a, b review.ScheduleCache) int {
		if a.Card != b.Card {
			return strings.Compare(a.Card, b.Card)
		}
		return strings.Compare(a.Template, b.Template)
	})

	raw, err := u.format.EncodeSchedules(now)
	// gomutants:disable-next-line BRANCH_IF reason="Marshaling the schedules cache with primitive fields cannot fail."
	if err != nil {
		return
	}
	// gomutants:disable-next-line CONDITIONALS_NEGATION reason="Cache write failure is reported without affecting the returned schedules."
	if err := u.Cache.Write(ctx, v.ID, raw); err != nil && u.Report != nil {
		u.Report("keep the schedules of "+string(v.ID), err)
	}
}
