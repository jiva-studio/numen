package modelcalls_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	modelcalldomain "github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls/modelcalltest"
)

func newCalls(w *modelcalltest.World, connections modelcalls.Connections, source connectionport.ProviderSource) *modelcalls.Calls {
	return modelcalls.NewCalls(connections, source, w.Clock, w.Waits.Wait, w.Notices.ReportSetAside)
}

func (s *setup) getConnections() modelcalls.Connections {
	return modelcalls.Connections{Resolve: s.world.Resolve, ReadSecrets: s.world.ReadSecrets, Rows: s.world.Rows.ListRows}
}

// purposes records the purpose each provider call is made for.
type purposes struct {
	source connectionport.ProviderSource
	mu     sync.Mutex
	list   []string
}

func (p *purposes) OpenProvider(ctx context.Context, pluginID string) (connectionport.Provider, func(), error) {
	provider, release, err := p.source.OpenProvider(ctx, pluginID)
	if err != nil {
		return nil, nil, err
	}
	return purposeProvider{Provider: provider, purposes: p}, release, nil
}

func (p *purposes) getList() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.list)
}

type purposeProvider struct {
	connectionport.Provider
	purposes *purposes
}

func (p purposeProvider) Call(
	ctx context.Context, operation string, call modelcalldomain.ProviderCall, payload []byte, send modelcalldomain.Send,
) ([]byte, error) {
	p.purposes.mu.Lock()
	p.purposes.list = append(p.purposes.list, plugindomain.GetHolder(ctx, "unnamed").Why)
	p.purposes.mu.Unlock()
	return p.Provider.Call(ctx, operation, call, payload, send)
}

type operationTitles []manifest.Operation

func (t operationTitles) ListOperationTitles() []manifest.Operation { return t }

func TestTheProviderIsCalledForTheOperationWithTheConnection(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	recorded := &purposes{source: s.world.Source}
	s.calls = newCalls(s.world, s.getConnections(), recorded)

	if _, err := s.complete(t); err != nil {
		t.Fatal(err)
	}

	if got, want := recorded.getList(), []string{"llm.complete with First"}; !slices.Equal(got, want) {
		t.Errorf("purposes = %q, want %q", got, want)
	}
}

func TestTheProviderIsCalledForTheTitleOfTheOperation(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	recorded := &purposes{source: s.world.Source}
	connections := s.getConnections()
	connections.Titles = operationTitles{{Name: modelcalltest.CompleteOperation, Title: "Complete text"}}
	s.calls = newCalls(s.world, connections, recorded)

	if _, err := s.complete(t); err != nil {
		t.Fatal(err)
	}

	if got, want := recorded.getList(), []string{"Complete text with First"}; !slices.Equal(got, want) {
		t.Errorf("purposes = %q, want %q", got, want)
	}
}

func TestTheConnectionThatAnswersIsReportedAlone(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	var answered []string
	connections := s.getConnections()
	connections.HandleAnswer = func(connectionID string) { answered = append(answered, connectionID) }
	s.calls = newCalls(s.world, connections, s.world.Source)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonRateLimited, 0))

	if _, err := s.complete(t); err != nil {
		t.Fatal(err)
	}

	if want := []string{s.two.ID}; !slices.Equal(answered, want) {
		t.Errorf("answered = %v, want %v", answered, want)
	}
}

func TestARowNamingAMissingConnectionFailsAsAMissingConnection(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Rows.Set(consumerID, modelcalltest.CompleteOperation, connectiondomain.Row{ConnectionID: "c0000dead"})

	_, err := s.complete(t)

	if err == nil || err.Error() != "c0000dead: connection missing" {
		t.Errorf("err = %v, want c0000dead: connection missing", err)
	}
}

func TestACallFailsWithTheErrorOfAConnectionThatCannotBeRead(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unreadable := errors.New("the connections are unreadable")
	connections := s.getConnections()
	connections.Resolve = func(connectionID string) (connectiondomain.Resolution, error) {
		if connectionID == s.one.ID {
			return connectiondomain.Resolution{}, unreadable
		}
		return s.world.Resolve(connectionID)
	}
	s.calls = newCalls(s.world, connections, s.world.Source)

	_, err := s.complete(t)

	if !errors.Is(err, unreadable) {
		t.Errorf("err = %v, want the failure to read the connection", err)
	}
	if got := s.world.Provider.Calls(); len(got) != 0 {
		t.Errorf("provider received %v after a connection could not be read", got)
	}
}

func TestACallFailsWithTheErrorOfTheRowsThatCannotBeRead(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unreadable := errors.New("the settings are unreadable")
	s.world.Rows.Err = unreadable

	if _, err := s.complete(t); !errors.Is(err, unreadable) {
		t.Errorf("err = %v, want the failure to read the rows", err)
	}
}

func TestADiscoveredRowSetAsideDoesNotHideTheNoticeOfAChosenRowAfterIt(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	const addressThree = "https://three.test/v1"
	three := s.world.AddServer(t, "Third", addressThree, "sk-three-0123456789")
	s.world.Rows.Set(consumerID, modelcalltest.CompleteOperation,
		connectiondomain.Row{ConnectionID: s.one.ID, Options: map[string]string{"model": "m"}, IsDiscovered: true},
		modelcalltest.CreateRow(s.two, "m"), modelcalltest.CreateRow(three, "m"))
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonPaymentRequired, 0))
	s.world.Provider.Fail(addressTwo, tryNext(connectiondomain.FailureReasonPaymentRequired, 0))

	if _, err := s.complete(t); err != nil {
		t.Fatal(err)
	}

	want := []connectiondomain.SetAside{{ConnectionID: s.two.ID, ConnectionName: "Second", Reason: connectiondomain.FailureReasonPaymentRequired, NextName: "Third"}}
	if got := s.world.Notices.List(); !slices.Equal(got, want) {
		t.Errorf("notices = %v, want %v", got, want)
	}
}

func TestACallCanceledWhileTheProviderWorksAsksItsRowOnce(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Block(addressOne)
	ctx, cancel := context.WithCancel(t.Context())
	failed := make(chan error, 1)
	go func() {
		_, err := s.callAs(ctx, consumerID, modelcalltest.CompleteOperation)
		failed <- err
	}()
	<-s.world.Provider.GetEntered()

	cancel()

	if err := <-failed; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := len(s.world.Provider.ListCallsTo(addressOne)); got != 1 {
		t.Errorf("the first row was asked %d times, want once", got)
	}
}
