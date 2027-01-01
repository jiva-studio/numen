package connection_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	modelcalldomain "github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls/modelcalltest"
)

func TestAnEmptyOrPartialListIsReturnedAndNotStored(t *testing.T) {
	for name, listed := range map[string]modelcalldomain.ListedOptions{
		"empty":   {},
		"partial": {Options: []modelcalldomain.Option{{Value: "model-1"}}, IsPartial: true},
	} {
		s := newOptionsSetup(t)
		s.world.Provider.SetListedOptions(address, listed)

		first, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
		if err != nil || !slices.Equal(first, listed.Options) {
			t.Fatalf("%s: options = %v, %v, want %v", name, first, err, listed.Options)
		}
		s.mustListModels(t)

		if calls := s.countCalls(); calls != 2 {
			t.Errorf("%s: the provider was asked %d times, want twice", name, calls)
		}
	}
}

func TestAnOutdatedListIsReturnedAtOnceAndReadAgain(t *testing.T) {
	for name, change := range map[string]func(*optionsSetup){
		"another version of the plugin": func(s *optionsSetup) {
			s.world.SetPluginVersion(modelcalltest.ProviderPluginID, "2.0.0")
		},
		"another configuration of the plugin": func(s *optionsSetup) {
			s.configs.set(modelcalltest.ProviderPluginID, "executable at another path")
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newOptionsSetup(t)
				s.mustListModels(t)
				change(s)
				s.world.Provider.SetListedOptions(address, modelcalldomain.ListedOptions{Options: []modelcalldomain.Option{{Value: "model-new"}}})
				s.world.Provider.Block(address)

				outdated, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
				if err != nil || len(outdated) != 2 || outdated[0].Value != "model-1" {
					t.Fatalf("options = %v, %v, want the outdated two while the provider lists", outdated, err)
				}
				s.mustListModels(t)
				synctest.Wait()
				s.world.Provider.ReleaseCalls(address)
				synctest.Wait()

				listed, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
				if err != nil || len(listed) != 1 || listed[0].Value != "model-new" || s.countCalls() != 2 {
					t.Errorf("options = %v, %v, calls = %d, want the new list after one more read", listed, err, s.countCalls())
				}
			})
		})
	}
}

func TestAnOutdatedListStaysWhenTheProviderFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.mustListModels(t)
		s.configs.set(modelcalltest.ProviderPluginID, "another build")
		s.world.Provider.Fail(address, &connectiondomain.TryNextError{Reason: connectiondomain.FailureReasonUnavailable})

		for range 2 {
			options, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
			synctest.Wait()
			if err != nil || len(options) != 2 {
				t.Errorf("options = %v, %v, want the outdated two", options, err)
			}
		}
	})
}

func TestOutdatedOptionListRetriesAfterARefreshFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.mustListModels(t)
		s.configs.set(modelcalltest.ProviderPluginID, "new configuration")
		s.world.Provider.Fail(address, &connectiondomain.TryNextError{Reason: connectiondomain.FailureReasonUnavailable})
		s.mustListModels(t)
		synctest.Wait()
		s.mustListModels(t)
		synctest.Wait()
		s.mustListModels(t)
		if calls := s.countCalls(); calls != 3 {
			t.Errorf("provider calls = %d, want the initial listing, failed refresh and successful retry", calls)
		}
	})
}

func TestAListOfAProviderWithAGrantIsReadAgainOnceTheConnectionsItReachesChange(t *testing.T) {
	s := newOptionsSetup(t)
	s.grants.set(modelcalltest.ProviderPluginID, "c0000wren@1")
	s.mustListModels(t)
	s.mustListModels(t)

	s.grants.set(modelcalltest.ProviderPluginID, "c0000wren@1,c0000lark@1")
	s.mustListModels(t)

	if calls := s.countCalls(); calls != 2 {
		t.Errorf("the provider was asked %d times, want twice", calls)
	}
}

func TestARefreshAsksThePluginPastItsOwnList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.mustListModels(t)
		if _, err := s.options.RefreshOptions(t.Context(), s.entry.ID, modelcalltest.ModelOption, nil, []string{modelcalltest.EmbedOperation}); err != nil {
			t.Fatal(err)
		}
		s.entry = s.world.Edit(t, s.entry, "First renamed")
		s.options.RefreshConnection(s.entry.ID)
		synctest.Wait()

		var fresh []bool
		for _, one := range s.world.Provider.Calls() {
			fresh = append(fresh, one.IsFresh)
		}
		if !slices.Equal(fresh, []bool{false, true, true}) {
			t.Errorf("fresh = %v, want the first listing alone answered from the list of the plugin", fresh)
		}
	})
}

func TestTheReasoningLevelsMayTakeAsLongAsTheModelsTheyAreReadFrom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.world.Provider.Block(address)
		result := make(chan error, 1)
		go func() {
			_, err := s.listReasoningLevels(t.Context(), "model-1")
			result <- err
		}()

		time.Sleep(29 * time.Second)
		synctest.Wait()
		s.world.Provider.ReleaseCalls(address)

		if err := <-result; err != nil {
			t.Errorf("the levels failed after 29 s: %v", err)
		}
	})
}

func TestAProviderWithAGrantHasTheLongerReadTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.grants.set(modelcalltest.ProviderPluginID, "")
		s.world.Provider.Block(address)
		result := make(chan error, 1)
		go func() {
			_, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
			result <- err
		}()

		time.Sleep(connection.ReadTimeout + time.Second)
		synctest.Wait()
		if len(result) != 0 {
			t.Fatalf("the read ended within the read timeout of a provider without a grant: %v", <-result)
		}
		time.Sleep(connection.GrantedReadTimeout)
		synctest.Wait()
		if len(result) == 0 {
			t.Error("the read did not give up after the read timeout of a provider with a grant")
		}
	})
}

func TestAProviderWithAGrantListsTheModelsOfAConnectionWhosePluginStartsFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		s.grants.set(modelcalltest.ProviderPluginID, "")
		s.world.Provider.Block(address)
		result := make(chan error, 1)
		go func() {
			_, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
			result <- err
		}()

		pluginStart, modelRead := 30*time.Second, 8*time.Second
		time.Sleep(pluginStart + modelRead)
		synctest.Wait()
		s.world.Provider.ReleaseCalls(address)

		if err := <-result; err != nil {
			t.Errorf("the read failed after a plugin start and a read of models: %v", err)
		}
	})
}

// firstHeldSource opens a provider whose first listing waits for release before it asks the provider of the
// world.
type firstHeldSource struct {
	*modelcalltest.Provider
	release chan struct{}
	listed  atomic.Int32
}

func (s *firstHeldSource) OpenProvider(context.Context, string) (connectionport.Provider, func(), error) {
	return s, func() {}, nil
}

func (s *firstHeldSource) ListOptions(
	ctx context.Context, operation string, call modelcalldomain.ProviderCall, query modelcalldomain.OptionsQuery,
) (modelcalldomain.ListedOptions, error) {
	if s.listed.Add(1) == 1 {
		<-s.release
	}
	return s.Provider.ListOptions(ctx, operation, call, query)
}

func TestAListOfAnEarlierRevisionDoesNotReplaceTheStoredListOfTheNewRevision(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newOptionsSetup(t)
		source := &firstHeldSource{Provider: s.world.Provider, release: make(chan struct{})}
		s.options = s.openOver(source)
		done := make(chan error, 1)
		go func() {
			_, err := s.listModels(t.Context(), modelcalltest.EmbedOperation)
			done <- err
		}()
		synctest.Wait()

		s.entry = s.world.Edit(t, s.entry, "First renamed")
		s.mustListModels(t)
		close(source.release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		s.mustListModels(t)

		if calls := s.countCalls(); calls != 2 {
			t.Errorf("the provider was asked %d times, want the two reads alone", calls)
		}
	})
}
