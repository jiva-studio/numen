package models_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/usecase/models"
)

// fakeModels are the connections that serve llm.chat and the models each lists by connection id. A
// connection without models in the map cannot list them, and one in delays answers after its wait, as one
// whose plugin starts first does.
type fakeModels struct {
	connections []conversation.ChatConnection
	models      map[string][]conversation.ModelOption
	delays      map[string]time.Duration
	onList      func(conversation.ChatConnection)
	err         error
}

func (f *fakeModels) ListConnections(context.Context) ([]conversation.ChatConnection, error) {
	return f.connections, f.err
}

func (f *fakeModels) ListModels(ctx context.Context, chat conversation.ChatConnection) ([]conversation.ModelOption, error) {
	if f.onList != nil {
		f.onList(chat)
	}
	if delay := f.delays[chat.ID]; delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	listed, isListed := f.models[chat.ID]
	if !isListed {
		return nil, errors.New("the service did not answer")
	}
	return listed, nil
}

func listOptions(t *testing.T, source *fakeModels) models.ModelList {
	t.Helper()
	lister, err := models.NewLister(source)
	if err != nil {
		t.Fatal(err)
	}
	listing, err := lister.ListOptions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return listing
}

func TestTheOptionsAreTheModelsOfEveryChatConnectionInOrder(t *testing.T) {
	listing := listOptions(t, &fakeModels{
		connections: []conversation.ChatConnection{
			{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
			{ID: "c-harbor", Name: "Harbor", ModelField: "model"},
		},
		models: map[string][]conversation.ModelOption{
			"c-meadow": {{ID: "wren-2", Title: "Wren 2"}, {ID: "heron-mini", Title: ""}},
			"c-harbor": {{ID: "gull-7b", Title: "Gull 7B"}},
		},
	})

	want := []models.Option{
		{Value: "c-meadow|wren-2", Title: "Meadow · Wren 2"},
		{Value: "c-meadow|heron-mini", Title: "Meadow · heron-mini"},
		{Value: "c-harbor|gull-7b", Title: "Harbor · Gull 7B"},
	}
	if !reflect.DeepEqual(listing.Options, want) || listing.IsPartial {
		t.Errorf("listing = %+v, want %+v whole", listing, want)
	}
}

func TestAConnectionWhoseModelsCannotBeListedIsLeftOutOfAPartialListing(t *testing.T) {
	listing := listOptions(t, &fakeModels{
		connections: []conversation.ChatConnection{
			{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
			{ID: "c-silent", Name: "Silent", ModelField: "model"},
		},
		models: map[string][]conversation.ModelOption{"c-meadow": {{ID: "wren-2", Title: "Wren 2"}}},
	})

	if !reflect.DeepEqual(listing.Options, []models.Option{{Value: "c-meadow|wren-2", Title: "Meadow · Wren 2"}}) || !listing.IsPartial {
		t.Errorf("listing = %+v, want Meadow alone, partial", listing)
	}
}

func TestAConnectionWithNoFieldOfModelsIsLeftOutOfAWholeListing(t *testing.T) {
	listing := listOptions(t, &fakeModels{
		connections: []conversation.ChatConnection{
			{ID: "c-quarry", Name: "Quarry", ModelField: ""},
			{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
		},
		models: map[string][]conversation.ModelOption{
			"c-meadow": {{ID: "wren-2", Title: "Wren 2"}},
			"c-quarry": {{ID: "flint", Title: "Flint"}},
		},
	})

	if !reflect.DeepEqual(listing.Options, []models.Option{{Value: "c-meadow|wren-2", Title: "Meadow · Wren 2"}}) || listing.IsPartial {
		t.Errorf("listing = %+v, want Meadow alone, whole", listing)
	}
}

func TestAConnectionWhosePluginStartsSlowlyIsListedOnTheFirstCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pluginStart, read := 30*time.Second, 8*time.Second
		listing := listOptions(t, &fakeModels{
			connections: []conversation.ChatConnection{
				{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
				{ID: "c-harbor", Name: "Harbor", ModelField: "model"},
			},
			models: map[string][]conversation.ModelOption{
				"c-meadow": {{ID: "wren-2", Title: "Wren 2"}},
				"c-harbor": {{ID: "gull-7b", Title: "Gull 7B"}},
			},
			delays: map[string]time.Duration{"c-harbor": pluginStart + read},
		})

		want := []models.Option{
			{Value: "c-meadow|wren-2", Title: "Meadow · Wren 2"},
			{Value: "c-harbor|gull-7b", Title: "Harbor · Gull 7B"},
		}
		if !reflect.DeepEqual(listing.Options, want) || listing.IsPartial {
			t.Errorf("listing = %+v, want %+v whole", listing, want)
		}
	})
}

func TestTheListingIncludesTheModelsReadBeforeTheCatalogTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
		defer cancel()
		connections := []conversation.ChatConnection{
			{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
			{ID: "c-harbor", Name: "Harbor", ModelField: "model"},
			{ID: "c-hill", Name: "Hill", ModelField: "model"},
			{ID: "c-beach", Name: "Beach", ModelField: "model"},
			{ID: "c-forest", Name: "Forest", ModelField: "model"},
		}
		source := &fakeModels{
			connections: connections,
			models:      map[string][]conversation.ModelOption{},
			delays:      map[string]time.Duration{},
		}
		for _, one := range connections {
			source.models[one.ID] = []conversation.ModelOption{{ID: "wren-2", Title: "Wren 2"}}
			source.delays[one.ID] = 40 * time.Second
		}
		lister, err := models.NewLister(source)
		if err != nil {
			t.Fatal(err)
		}

		listing, err := lister.ListOptions(ctx)

		if err != nil || ctx.Err() != nil || !listing.IsPartial || len(listing.Options) != 4 {
			t.Fatalf("listing = %+v, err = %v, caller = %v, want four models before the caller's deadline", listing, err, ctx.Err())
		}
		for i, option := range listing.Options {
			if want := connections[i].ID + "|wren-2"; option.Value != want {
				t.Errorf("model %d = %q, want %q", i, option.Value, want)
			}
		}
	})
}

func TestTheCatalogTimeoutWithoutAnyModelIsAListingFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lister, err := models.NewLister(&fakeModels{
			connections: []conversation.ChatConnection{{ID: "c-meadow", Name: "Meadow", ModelField: "model"}},
			models:      map[string][]conversation.ModelOption{"c-meadow": {{ID: "wren-2"}}},
			delays:      map[string]time.Duration{"c-meadow": 2 * time.Minute},
		})
		if err != nil {
			t.Fatal(err)
		}

		_, err = lister.ListOptions(t.Context())

		if !errors.Is(err, models.ErrNotListed) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want the listing failure with its deadline", err)
		}
	})
}

func TestAListingInWhichEveryConnectionFailedIsTheFailureOfEach(t *testing.T) {
	lister, err := models.NewLister(&fakeModels{
		connections: []conversation.ChatConnection{
			{ID: "c-silent", Name: "Silent", ModelField: "model"},
			{ID: "c-quiet", Name: "Quiet", ModelField: "model"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = lister.ListOptions(t.Context())

	if !errors.Is(err, models.ErrNotListed) {
		t.Fatalf("err = %v, want ErrNotListed", err)
	}
	for _, want := range []string{"Silent: the service did not answer", "Quiet: the service did not answer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to hold %q", err, want)
		}
	}
}

func TestAConnectionWithNoModelsIsAnEmptyWholeListing(t *testing.T) {
	listing := listOptions(t, &fakeModels{
		connections: []conversation.ChatConnection{{ID: "c-meadow", Name: "Meadow", ModelField: "model"}},
		models:      map[string][]conversation.ModelOption{"c-meadow": {}},
	})

	if len(listing.Options) != 0 || listing.IsPartial {
		t.Errorf("listing = %+v, want empty and whole", listing)
	}
}

func TestACanceledContextStopsTheListingWithItsError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	lister, err := models.NewLister(&fakeModels{
		connections: []conversation.ChatConnection{
			{ID: "c-meadow", Name: "Meadow", ModelField: "model"},
		},
		onList: func(conversation.ChatConnection) {
			cancel()
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := lister.ListOptions(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestTheOptionsOfAChoiceNameTheConnectionAndTheModel(t *testing.T) {
	listing := listOptions(t, &fakeModels{
		connections: []conversation.ChatConnection{{ID: "md.numen.connections.llm/ollama/Desk|Lab", Name: "Desk", ModelField: "model"}},
		models:      map[string][]conversation.ModelOption{"md.numen.connections.llm/ollama/Desk|Lab": {{ID: "qwen|2.5", Title: "Qwen"}}},
	})

	choice, isChoice := conversation.ParseChoice(listing.Options[0].Value)
	if !isChoice || choice.ConnectionID != "md.numen.connections.llm/ollama/Desk|Lab" || choice.ModelID != "qwen|2.5" {
		t.Errorf("the value %q names %+v", listing.Options[0].Value, choice)
	}
}

func TestAListingOfTheConnectionsThatFailsIsTheError(t *testing.T) {
	failure := errors.New("the core is gone")
	lister, err := models.NewLister(&fakeModels{err: failure})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := lister.ListOptions(t.Context()); !errors.Is(err, failure) {
		t.Errorf("err = %v, want the failure of the listing", err)
	}
}

func TestNewListerRejectsNilModels(t *testing.T) {
	if lister, err := models.NewLister(nil); lister != nil || err == nil {
		t.Fatalf("NewLister(nil) = (%v, %v), want nil, error", lister, err)
	}
}
