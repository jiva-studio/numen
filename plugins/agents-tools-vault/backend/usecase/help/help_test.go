package help_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/help"
)

func newTopic(id, title, description string) host.HelpTopic {
	return host.HelpTopic{PluginID: "org.example." + id, PluginName: title, ID: id, Title: title, Description: description, IsEnabled: true}
}

func newHelp() *testsupport.Help {
	return &testsupport.Help{
		Topics: []host.HelpTopic{
			newTopic("diagrams", "Diagrams", "Draw a flowchart, a sequence or a class diagram in a note."),
			newTopic("math", "Math", "Add a formula or an equation to a note, written in LaTeX."),
			newTopic("callouts", "Callouts", "Mark a warning or a tip box in a note."),
			newTopic("tables", "Tables", "Write a table of rows and columns in a note."),
			newTopic("images", "Images", "Put a picture or a photo into a note."),
			newTopic("subscription", "Subscription", "Cancel or change the paid plan."),
			newTopic("sync", "Sync", "Keep a vault the same on the phone and the computer."),
			newTopic("connections", "Connections", "Add a key of a model provider."),
			newTopic("transcripts", "Transcripts", "Turn a recording or speech into text."),
			newTopic("cards", "Flashcards", "Review cards and add one to a deck."),
		},
		Texts: nil,
		Err:   nil,
	}
}

func listIDs(topics []host.HelpTopic) []string {
	ids := make([]string, len(topics))
	for i, topic := range topics {
		ids[i] = topic.ID
	}
	return ids
}

func TestAQueryFindsItsTopicFirst(t *testing.T) {
	for query, want := range map[string]string{
		"add a formula to a note": "math",
		"equation":                "math",
		"LaTeX":                   "math",
		"flowchart":               "diagrams",
		"diagram":                 "diagrams",
		"warning box":             "callouts",
		"how do I cancel my plan": "subscription",
		"picture":                 "images",
		"columns":                 "tables",
		"speech":                  "transcripts",
		"phone":                   "sync",
		"provider key":            "connections",
	} {
		got, err := help.New(newHelp()).Search(t.Context(), query, 0)
		if err != nil {
			t.Fatal(err)
		}

		if got.IsEveryTopic || len(got.Topics) == 0 || got.Topics[0].ID != want {
			t.Errorf("%q found %v, want %s first", query, listIDs(got.Topics), want)
		}
	}
}

func TestTopicsWithMoreWordsOfTheQueryComeFirst(t *testing.T) {
	got, err := help.New(newHelp()).Search(t.Context(), "recording formula equation", 0)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"math", "transcripts"}; !slices.Equal(listIDs(got.Topics), want) {
		t.Errorf("found %v, want %v", listIDs(got.Topics), want)
	}
}

func TestShortAndCommonWordsAreIgnored(t *testing.T) {
	for _, query := range []string{"to", "a of in", "note", ""} {
		got, err := help.New(newHelp()).Search(t.Context(), query, 0)
		if err != nil {
			t.Fatal(err)
		}

		if !got.IsEveryTopic || got.Total != 10 || len(got.Topics) != 10 || got.NextOffset != 0 {
			t.Errorf("%q gave %v of %d, want the list of all topics", query, listIDs(got.Topics), got.Total)
		}
	}
}

func newManyTopics(count int, description string) *testsupport.Help {
	source := &testsupport.Help{Topics: nil, Texts: nil, Err: nil}
	for i := range count {
		source.Topics = append(source.Topics, newTopic(fmt.Sprintf("topic-%03d", i), "Subject", description))
	}
	return source
}

func TestAQueryReturnsAtMostTenTopics(t *testing.T) {
	source := newManyTopics(60, "Filler.")
	for i := range 12 {
		source.Topics[i].Description = "Herons."
	}

	got, err := help.New(source).Search(t.Context(), "heron", 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Topics) != help.MaxMatches || got.IsEveryTopic {
		t.Errorf("found %d topics, want %d", len(got.Topics), help.MaxMatches)
	}
}

func TestTheListOfAllTopicsHasPages(t *testing.T) {
	useCase := help.New(newManyTopics(help.PageSize+3, "Filler."))

	first, err := useCase.Search(t.Context(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := useCase.Search(t.Context(), "", first.NextOffset)
	if err != nil {
		t.Fatal(err)
	}
	past, err := useCase.Search(t.Context(), "", 500)
	if err != nil {
		t.Fatal(err)
	}

	if len(first.Topics) != help.PageSize || first.NextOffset != help.PageSize || len(second.Topics) != 3 || second.NextOffset != 0 {
		t.Errorf("pages of %d and %d topics, next %d and %d", len(first.Topics), len(second.Topics), first.NextOffset, second.NextOffset)
	}
	if len(past.Topics) != 0 || past.NextOffset != 0 {
		t.Errorf("past the end: %+v", past)
	}
	if _, err := useCase.Search(t.Context(), "", -1); err == nil {
		t.Error("took a negative offset")
	}
}

func TestReadSplitsTheIDIntoPluginAndTopic(t *testing.T) {
	source := newHelp()
	source.Texts = map[string]string{"org.example.math/math": "Write $x$."}

	got, err := help.New(source).Read(t.Context(), "org.example.math/math")

	if err != nil || got.Text != "Write $x$." {
		t.Errorf("read %+v and %v", got, err)
	}
	for _, id := range []string{"math", "org.example.math/tables", ""} {
		if _, err := help.New(source).Read(t.Context(), id); err == nil || !strings.Contains(err.Error(), "no help topic") {
			t.Errorf("%q: %v", id, err)
		}
	}
}

func TestAFailureOfTheHostIsReturned(t *testing.T) {
	source := newHelp()
	source.Err = errors.New("the host is gone")

	if _, err := help.New(source).Search(t.Context(), "math", 0); !errors.Is(err, source.Err) {
		t.Errorf("search: %v", err)
	}
	if _, err := help.New(source).Read(t.Context(), "org.example.math/math"); !errors.Is(err, source.Err) {
		t.Errorf("read: %v", err)
	}
}
