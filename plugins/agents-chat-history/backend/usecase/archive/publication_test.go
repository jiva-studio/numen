package archive

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

const (
	publicationChat     = "00000000-0000-4000-8000-000000000001"
	publicationQuestion = "00000000-0000-4000-8000-000000000002"
	publicationAnswer   = "00000000-0000-4000-8000-000000000003"
	publicationRun      = "00000000-0000-4000-8000-000000000004"
)

func createPublicationQueue(t *testing.T) (*publicationQueue, *Archive) {
	t.Helper()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	a := New("writing", records.New(hosttest.New("writing").Store()), clock)
	start := Start{ChatID: publicationChat, ParentID: "", Text: "Wolves\nDraft outline", Agent: "agent", Model: "",
		Reference: conversation.Reference{QuestionID: publicationQuestion, AnswerID: publicationAnswer, RunID: publicationRun}}
	if _, err := a.BeginTurn(t.Context(), start); err != nil {
		t.Fatal(err)
	}
	q := newPublicationQueue(a)
	q.setGeneration(1)
	return q, a
}

func sendPublication(t *testing.T, q *publicationQueue) publication {
	t.Helper()
	var sent publication
	ok, err := q.publishNext(t.Context(), func(_ context.Context, job publication) error {
		sent = job
		return nil
	})
	if !ok || err != nil {
		t.Fatalf("queue: %v, %v", ok, err)
	}
	return sent
}

func finishPublication(t *testing.T, a *Archive, status, failure string) {
	t.Helper()
	out := Output{ChatID: publicationChat, RunID: publicationRun, Sequence: 2, Text: "", Status: status, Failure: failure, Agent: "", Model: ""}
	if err := a.FinishTurn(t.Context(), out); err != nil {
		t.Fatal(err)
	}
}

func appendPublication(t *testing.T, a *Archive, text string) {
	t.Helper()
	out := Output{ChatID: publicationChat, RunID: publicationRun, Sequence: 1, Text: text, Status: "", Failure: "", Agent: "", Model: ""}
	if err := a.AppendOutput(t.Context(), out); err != nil {
		t.Fatal(err)
	}
}

func TestPublicationOnlySendsChangedVisibleText(t *testing.T) {
	q, a := createPublicationQueue(t)
	start := sendPublication(t, q)
	if len(start.Fragments) != 2 || start.Fragments[0].Selector != "" || start.Fragments[1].Selector != publicationQuestion {
		t.Fatalf("initial publication: %+v", start)
	}
	if start.Fragments[0].Turn != -1 || start.Fragments[0].RunID != "" ||
		start.Fragments[1].Turn != 0 || start.Fragments[1].RunID != publicationRun {
		t.Fatal("missing question or title identity")
	}
	appendPublication(t, a, "Partial answer")
	if pending := sendPublication(t, q); pending.ChatID != "" {
		t.Fatalf("pending answer: %+v", pending)
	}
	finishPublication(t, a, conversation.Completed, "")
	answer := sendPublication(t, q)
	if answer.BaseRevision != start.Revision || len(answer.Fragments) != 1 || answer.Fragments[0].Selector != publicationAnswer {
		t.Fatalf("completed answer: %+v", answer)
	}
	if answer.Fragments[0].RunID != publicationRun || answer.Fragments[0].Turn != 0 {
		t.Fatal("missing answer identity")
	}
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	renamed := sendPublication(t, q)
	if len(renamed.Fragments) != 1 || renamed.Fragments[0].Selector != "" || renamed.Fragments[0].Text != "Atlas" {
		t.Fatalf("rename: %+v", renamed)
	}
}

func TestPublicationIncludesSettledPartialAnswersWithoutErrors(t *testing.T) {
	for _, status := range []string{conversation.Stopped, conversation.Failed, conversation.Interrupted} {
		t.Run(status, func(t *testing.T) {
			q, a := createPublicationQueue(t)
			appendPublication(t, a, "Visible reply")
			failure := ""
			if status == conversation.Failed {
				failure = "internal error"
			}
			finishPublication(t, a, status, failure)
			job := sendPublication(t, q)
			if len(job.Fragments) != 3 || job.Fragments[2].Text != "Visible reply" || job.Fragments[2].Author != "agent" {
				t.Fatalf("settled partial answer: %+v", job)
			}
		})
	}
}

func TestPublicationRetainsRunOrderForRepeatedQuestions(t *testing.T) {
	q, a := createPublicationQueue(t)
	appendPublication(t, a, "Visible reply")
	finishPublication(t, a, conversation.Completed, "")
	first := sendPublication(t, q)
	next := Start{ChatID: publicationChat, ParentID: publicationAnswer, Text: "Wolves\nDraft outline", Agent: "agent",
		Reference: conversation.Reference{RunID: "00000000-0000-4000-8000-000000000005",
			QuestionID: "00000000-0000-4000-8000-000000000006", AnswerID: "00000000-0000-4000-8000-000000000007"}}
	if _, err := a.BeginTurn(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	second := sendPublication(t, q)
	if second.BaseRevision != first.Revision || len(second.Fragments) != 1 {
		t.Fatalf("next turn: %+v", second)
	}
	question := second.Fragments[0]
	if question.Hash != first.Fragments[1].Hash || question.Selector != next.Reference.QuestionID ||
		question.RunID != next.Reference.RunID || question.Turn != 1 {
		t.Fatalf("repeated question: %+v", question)
	}
}

func TestPublicationRetriesAndRebuildsFromTheCatalog(t *testing.T) {
	q, a := createPublicationQueue(t)
	failure := errors.New("index unavailable")
	var attempted publication
	_, err := q.publishNext(t.Context(), func(_ context.Context, job publication) error {
		attempted = job
		return failure
	})
	if !errors.Is(err, failure) || !reflect.DeepEqual(sendPublication(t, q), attempted) {
		t.Fatalf("retry: %v", err)
	}
	if ok, err := q.publishNext(t.Context(), nil); ok || err != nil {
		t.Fatalf("repeated publication: %v, %v", ok, err)
	}
	restarted := newPublicationQueue(New(a.vaultID, a.records, a.clock))
	restarted.setGeneration(1)
	if job := sendPublication(t, restarted); !reflect.DeepEqual(job, attempted) {
		t.Fatalf("restarted publication: %+v", job)
	}
	q.setGeneration(2)
	if reset := sendPublication(t, q); reset.Generation != 2 || reset.BaseRevision != 0 || len(reset.Fragments) != 2 {
		t.Fatalf("rebuilt publication: %+v", reset)
	}
}

func TestPublicationRejectsAnAcknowledgmentAfterDeletion(t *testing.T) {
	q, a := createPublicationQueue(t)
	_, err := q.publishNext(t.Context(), func(ctx context.Context, job publication) error {
		return a.Delete(ctx, job.ChatID)
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("delayed confirmation: %v", err)
	}
	restarted := newPublicationQueue(New(a.vaultID, a.records, a.clock))
	restarted.setGeneration(1)
	job := sendPublication(t, restarted)
	if !job.IsDeleted || job.Revision != 2 || len(job.Fragments) != 0 {
		t.Fatalf("deletion: %+v", job)
	}
}

func TestPublicationResendsAFullSnapshotAfterARevisionConflict(t *testing.T) {
	q, a := createPublicationQueue(t)
	sendPublication(t, q)
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	_, err := q.publishNext(t.Context(), func(_ context.Context, _ publication) error {
		return conversation.ErrConflict
	})
	if !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("conflicting publication: %v", err)
	}
	snapshot := sendPublication(t, q)
	if snapshot.BaseRevision != 0 || len(snapshot.Fragments) != 2 || snapshot.Fragments[0].Text != "Atlas" {
		t.Fatalf("snapshot: %+v", snapshot)
	}
}

func TestPublicationDisableCancelsAnOutstandingCall(t *testing.T) {
	q, _ := createPublicationQueue(t)
	ctx, stop := q.start(t.Context())
	defer stop()
	_, err := q.publishNext(ctx, func(_ context.Context, _ publication) error {
		q.setGeneration(0)
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled publication: %v", err)
	}
	if ok, err := q.publishNext(t.Context(), nil); ok || err != nil {
		t.Fatalf("disabled queue: %v, %v", ok, err)
	}
	q.setGeneration(2)
	if job := sendPublication(t, q); len(job.Fragments) != 2 || job.Generation != 2 {
		t.Fatalf("enabled queue: %+v", job)
	}
}

func TestPublicationReadsLongRepliesByStableSelector(t *testing.T) {
	q, a := createPublicationQueue(t)
	text := strings.Repeat("волки 🐺", 7000)
	appendPublication(t, a, text)
	finishPublication(t, a, conversation.Completed, "")
	job := sendPublication(t, q)
	var read strings.Builder
	for _, part := range job.Fragments[2:] {
		locator := publicationLocator{ChatID: job.ChatID, Generation: job.Generation, Revision: job.Revision,
			Selector: part.Selector, Start: part.Start, Length: len(part.Text), Hash: part.Hash}
		got, err := q.readFragment(t.Context(), locator)
		if err != nil || !utf8.ValidString(got.Text) || part.Selector != publicationAnswer || part.Start != read.Len() {
			t.Fatalf("fragment %d: %v", part.Start, err)
		}
		if got.Offset != len(utf16.Encode([]rune(read.String()))) || got.Revision != job.Revision {
			t.Fatalf("incorrect source coordinates at byte %d", part.Start)
		}
		read.WriteString(got.Text)
	}
	if read.String() != text {
		t.Fatal("reply changed in transit")
	}
}

func TestPublicationReaderRejectsChangedAndDisabledSources(t *testing.T) {
	q, a := createPublicationQueue(t)
	job := sendPublication(t, q)
	title := job.Fragments[0]
	locator := publicationLocator{ChatID: job.ChatID, Generation: job.Generation, Revision: job.Revision,
		Selector: title.Selector, Start: title.Start, Length: len(title.Text), Hash: title.Hash}
	locator.Hash[0]++
	if _, err := q.readFragment(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("wrong Hash: %v", err)
	}
	locator.Hash = title.Hash
	if err := a.Rename(t.Context(), publicationChat, "Atlas"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.readFragment(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("obsolete Revision: %v", err)
	}
	q.setGeneration(0)
	if _, err := q.readFragment(t.Context(), locator); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("disabled reader: %v", err)
	}
}

func TestPublicationWorkerWakesForChangesDuringAFailedSend(t *testing.T) {
	q, a := createPublicationQueue(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var jobs []publication
	q.index = &testIndex{generation: 1, publish: func(ctx context.Context, update ports.Publication) error {
		job := publication(update)
		jobs = append(jobs, job)
		if len(jobs) == 1 {
			if err := a.Rename(ctx, job.ChatID, "Atlas"); err != nil {
				t.Fatal(err)
			}
			return errors.New("index unavailable")
		}
		cancel()
		return nil
	}}
	q.isEnabled = true
	worker := publicationWorker{queue: q}
	worker.run(ctx, a)
	if len(jobs) != 2 || jobs[1].Revision <= jobs[0].Revision ||
		jobs[1].Fragments[0].Text != "Atlas" {
		t.Fatalf("worker: %+v", jobs)
	}
}
