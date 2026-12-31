package reranking_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/usecase/reranking"
)

const (
	gteID = "onnx-community/gte-multilingual-reranker-base"
	bgeID = "onnx-community/bge-reranker-v2-m3-ONNX"
)

// waitLimit bounds a wait on a goroutine of the use case, so a test that fails does not hang.
const waitLimit = 10 * time.Second

type shippedSource struct{}

func (shippedSource) Load(func(file string, err error)) (*profile.Profiles, error) {
	return profilefiles.GetShippedProfiles()
}

type scorePairs struct {
	query     string
	documents []string
}

type fakeScorer struct {
	mu       sync.Mutex
	profile  profile.Profile
	score    func(query string, documents []string) []float32
	calls    []scorePairs
	isClosed bool
}

func (f *fakeScorer) ScorePairs(_ context.Context, query string, documents []string) ([]float32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, scorePairs{query: query, documents: slices.Clone(documents)})
	return f.score(query, documents), nil
}

func (f *fakeScorer) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isClosed = true
	return nil
}

func (f *fakeScorer) getCalls() []scorePairs {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeScorer) getIsClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.isClosed
}

func scoreByLength(_ string, documents []string) []float32 {
	scores := make([]float32, len(documents))
	for i, document := range documents {
		scores[i] = float32(len(document)) / 100
	}
	return scores
}

type opener struct {
	mu      sync.Mutex
	score   func(query string, documents []string) []float32
	err     error
	opened  []*fakeScorer
	release chan struct{}
	started chan context.Context
}

func newOpener() *opener {
	return &opener{score: scoreByLength}
}

func (o *opener) open(ctx context.Context, p profile.Profile) (ports.Scorer, error) {
	if o.started != nil {
		o.started <- ctx
	}
	if o.release != nil {
		<-o.release
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.err != nil {
		return nil, o.err
	}
	scorer := &fakeScorer{profile: p, score: o.score}
	o.opened = append(o.opened, scorer)
	return scorer, nil
}

func (o *opener) getScorers() []*fakeScorer {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.opened)
}

type reports struct {
	mu    sync.Mutex
	texts []string
}

func (r *reports) report(what string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.texts = append(r.texts, what+": "+err.Error())
}

func (r *reports) getTexts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.texts)
}

type stubTurn struct {
	err error
}

func (s stubTurn) Release() error { return s.err }

func (stubTurn) WatchWaiting() <-chan struct{} { return nil }

func grantTurn(context.Context, host.Work) (host.Turn, error) { return stubTurn{}, nil }

func newRerankingUseCase(t *testing.T, open *opener, report *reports) *reranking.Reranker {
	t.Helper()
	r, err := reranking.New(shippedSource{}, open.open, grantTurn, report.report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}

func callFor(model string) connection.Call {
	call := connection.Call{ConnectionID: "local-reranker:Local reranker", Type: "local-reranker"}
	if model != "" {
		call.Options = map[string]string{llm.OptionModel: model}
	}
	return call
}

func checkFailure(t *testing.T, err error, isTryNext bool, reason connection.Reason) {
	t.Helper()
	retryAfter, gotTryNext := connection.IsTryNext(err)
	if isTryNext && !gotTryNext {
		t.Fatalf("error = %v, want a try-next failure", err)
	}
	if isTryNext && retryAfter != 0 {
		t.Errorf("retryAfter = %v, want 0", retryAfter)
	}
	if !isTryNext && !connection.IsStop(err) {
		t.Fatalf("error = %v, want a stop failure", err)
	}
	if !strings.HasSuffix(err.Error(), reason.String()) {
		t.Errorf("error = %q, want the reason %q", err, reason)
	}
}

func gardenDocuments() []string {
	return []string{
		"Tomatoes need full sun.",
		"A tomato plant grown in a pot needs water every morning in July.",
		"The tram leaves at nine.",
	}
}

func TestRerankScoresTheDocumentsInTheirOrder(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	result, err := r.Rerank(t.Context(), callFor(""), "how often to water tomatoes", gardenDocuments())

	if err != nil {
		t.Fatal(err)
	}
	if want := scoreByLength("", gardenDocuments()); !slices.Equal(result, want) {
		t.Errorf("scores = %v, want %v in the order of the documents", result, want)
	}
	opened := open.getScorers()
	if len(opened) != 1 || len(opened[0].getCalls()) != 1 || !slices.Equal(opened[0].getCalls()[0].documents, gardenDocuments()) {
		t.Errorf("the scorer was not given the documents in their order: %+v", opened)
	}
}

func TestRerankWithNoModelRunsTheDefaultProfile(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	if _, err := r.Rerank(t.Context(), callFor(""), "tomatoes", gardenDocuments()); err != nil {
		t.Fatal(err)
	}

	if opened := open.getScorers(); len(opened) != 1 || opened[0].profile.ID != profile.DefaultModel {
		t.Errorf("opened %+v, want the default profile %s", opened, profile.DefaultModel)
	}
}

func TestRerankOfAModelNamedByAliasRunsItsProfile(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	if _, err := r.Rerank(t.Context(), callFor("BGE-Reranker-v2-M3"), "tomatoes", gardenDocuments()); err != nil {
		t.Fatal(err)
	}

	if opened := open.getScorers(); len(opened) != 1 || opened[0].profile.ID != bgeID || opened[0].profile.MaxTokens != 512 {
		t.Errorf("opened %+v, want the bge profile", opened)
	}
}

func TestRerankWithNoDocumentsLoadsNoModel(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	result, err := r.Rerank(t.Context(), callFor(""), "tomatoes", nil)

	if err != nil || len(result) != 0 {
		t.Errorf("Rerank = %v, %v, want no scores", result, err)
	}
	if opened := open.getScorers(); len(opened) != 0 {
		t.Errorf("opened %d models for no document", len(opened))
	}
}

func TestRerankOfAnEndedCallWithNoDocumentsReturnsTheContextError(t *testing.T) {
	r := newRerankingUseCase(t, newOpener(), &reports{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := r.Rerank(ctx, callFor(""), "tomatoes", nil)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestRerankOfAnUnknownModelIsAStop(t *testing.T) {
	open := newOpener()
	report := &reports{}
	r := newRerankingUseCase(t, open, report)

	_, err := r.Rerank(t.Context(), callFor("owner/unknown-reranker"), "tomatoes", gardenDocuments())

	checkFailure(t, err, false, connection.ReasonInvalidRequest)
	if strings.Contains(err.Error(), "owner/unknown-reranker") {
		t.Errorf("the failure %q carries the text of the plugin", err)
	}
	if texts := report.getTexts(); len(texts) != 1 || !strings.Contains(texts[0], "owner/unknown-reranker") {
		t.Errorf("reported %q, want the unknown model named", texts)
	}
	if opened := open.getScorers(); len(opened) != 0 {
		t.Errorf("opened %d models for an unknown one", len(opened))
	}
}

func TestRerankOfAModelThatDoesNotOpenIsTryNext(t *testing.T) {
	open := newOpener()
	open.err = errors.New("onnxruntime: the library at /opt/ort is not loadable")
	report := &reports{}
	r := newRerankingUseCase(t, open, report)

	_, err := r.Rerank(t.Context(), callFor(""), "tomatoes", gardenDocuments())

	checkFailure(t, err, true, connection.ReasonUnavailable)
	if texts := report.getTexts(); len(texts) != 1 || !strings.Contains(texts[0], "not loadable") || !strings.Contains(texts[0], bgeID) {
		t.Errorf("reported %q, want the open failure with the profile id", texts)
	}
}

func TestRerankOfTheSameProfileKeepsTheLoadedModel(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})
	query := "tomatoes"

	for _, model := range []string{"", bgeID, "bge-reranker-v2-m3"} {
		if _, err := r.Rerank(t.Context(), callFor(model), query, gardenDocuments()); err != nil {
			t.Fatal(err)
		}
	}

	if opened := open.getScorers(); len(opened) != 1 || opened[0].getIsClosed() {
		t.Errorf("opened %d models, want one kept open", len(opened))
	}
}

func TestRerankOfAnotherProfileClosesTheLoadedModel(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})
	query := "tomatoes"

	if _, err := r.Rerank(t.Context(), callFor(gteID), query, gardenDocuments()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Rerank(t.Context(), callFor(bgeID), query, gardenDocuments()); err != nil {
		t.Fatal(err)
	}

	opened := open.getScorers()
	if len(opened) != 2 || opened[0].profile.ID != gteID || opened[1].profile.ID != bgeID {
		t.Fatalf("opened %+v, want gte then bge", opened)
	}
	if !opened[0].getIsClosed() || opened[1].getIsClosed() {
		t.Errorf("gte closed %v, bge closed %v, want gte closed and bge open", opened[0].getIsClosed(), opened[1].getIsClosed())
	}
}

func TestCloseClosesTheLoadedModel(t *testing.T) {
	open := newOpener()
	r, err := reranking.New(shippedSource{}, open.open, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Rerank(t.Context(), callFor(""), "tomatoes", gardenDocuments()); err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	if opened := open.getScorers(); len(opened) != 1 || !opened[0].getIsClosed() {
		t.Errorf("the loaded model stays open after Close")
	}
}

func TestModelStaysOpenWhileARequestWaitsForItsTurn(t *testing.T) {
	for name, finish := range map[string]func(context.Context, *reranking.Reranker) error{
		"close": func(_ context.Context, r *reranking.Reranker) error { return r.Close() },
		"switch": func(ctx context.Context, r *reranking.Reranker) error {
			_, err := r.Rerank(ctx, callFor(gteID), "q", []string{"d"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				open := newOpener()
				grant := make(chan struct{})
				queue := func(context.Context, host.Work) (host.Turn, error) {
					<-grant
					return stubTurn{}, nil
				}
				r, err := reranking.New(shippedSource{}, open.open, queue, (&reports{}).report)
				if err != nil {
					t.Fatal(err)
				}
				scored := make(chan error, 1)
				go func() {
					_, err := r.Rerank(t.Context(), callFor(bgeID), "q", []string{"d"})
					scored <- err
				}()
				synctest.Wait()
				finished := make(chan error, 1)
				go func() { finished <- finish(t.Context(), r) }()
				synctest.Wait()
				models := open.getScorers()
				if len(models) != 1 || models[0].getIsClosed() || len(finished) != 0 {
					t.Error("the model closed or was replaced while a request held it")
				}
				close(grant)
				if err := <-scored; err != nil {
					t.Error(err)
				}
				if err := <-finished; err != nil {
					t.Error(err)
				}
				if len(models) == 1 && !models[0].getIsClosed() {
					t.Error("the old model stayed open after the request")
				}
				if err := r.Close(); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

func TestRerankWithTheWrongNumberOfScoresIsTryNext(t *testing.T) {
	open := newOpener()
	open.score = func(string, []string) []float32 { return []float32{0.9} }
	report := &reports{}
	r := newRerankingUseCase(t, open, report)

	_, err := r.Rerank(t.Context(), callFor(""), "tomatoes", gardenDocuments())

	checkFailure(t, err, true, connection.ReasonUnavailable)
	if texts := report.getTexts(); len(texts) != 1 {
		t.Errorf("reported %q, want the wrong count reported once", texts)
	}
}

func TestCanceledCallDoesNotCancelTheLoad(t *testing.T) {
	synctest.Test(t, checkCanceledCallKeepsTheLoad)
}

func checkCanceledCallKeepsTheLoad(t *testing.T) {
	open := newOpener()
	open.release = make(chan struct{})
	open.started = make(chan context.Context, 2)
	r := newRerankingUseCase(t, open, &reports{})
	query := "tomatoes"
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)

	go func() {
		_, err := r.Rerank(ctx, callFor(""), query, gardenDocuments())
		first <- err
	}()
	var loadCtx context.Context
	select {
	case loadCtx = <-open.started:
	case <-time.After(waitLimit):
		t.Fatal("the first call did not start a load")
	}
	cancel()
	select {
	case err := <-first:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("canceled call = %v, want context.Canceled", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("the canceled call waits for the load")
	}
	if loadCtx.Err() != nil {
		t.Errorf("the load was canceled with the call: %v", loadCtx.Err())
	}
	close(open.release)

	result, err := r.Rerank(t.Context(), callFor(""), query, gardenDocuments())

	if err != nil || len(result) != len(gardenDocuments()) {
		t.Fatalf("Rerank after the load = %v, %v", result, err)
	}
	if opened := open.getScorers(); len(opened) != 1 {
		t.Errorf("opened %d models, want the one load the canceled call started", len(opened))
	}
}

func TestListModelsListsTheProfilesWithATier(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	listed, err := r.ListModels(t.Context(), callFor(""), connection.OptionsQuery{Operations: []string{llm.OperationRerank}})

	if err != nil {
		t.Fatal(err)
	}
	want := []connection.Option{
		{Value: bgeID, Title: "BGE reranker v2 M3 (default, 571 MB)"},
		{Value: gteID, Title: "GTE multilingual reranker (smaller, 341 MB)"},
	}
	if !slices.Equal(listed.Options, want) || listed.IsPartial {
		t.Errorf("listed %+v, want %+v and not partial", listed, want)
	}
	if opened := open.getScorers(); len(opened) != 0 {
		t.Errorf("listing the models opened %d of them", len(opened))
	}
}

func TestDetectConnectionsAnswersOneLocalReranker(t *testing.T) {
	open := newOpener()
	r := newRerankingUseCase(t, open, &reports{})

	found, err := r.DetectConnections(t.Context(), connection.Call{Type: "local-reranker"})

	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "Local reranker" || len(found[0].Fields) != 0 || found[0].Path != "" {
		t.Errorf("detected %+v, want one Local reranker with no fields and no path", found)
	}
	if opened := open.getScorers(); len(opened) != 0 {
		t.Errorf("detecting the connection opened %d models", len(opened))
	}
}

func TestLocalRerankingWaitsAtTheProviderCallsPriority(t *testing.T) {
	stopped := errors.New("queue stopped")
	open := &opener{score: scoreByLength}
	call := callFor(gteID)
	queue := func(_ context.Context, work host.Work) (host.Turn, error) {
		if work.IsUserStarted != (call.Priority == connection.PriorityInteractive) {
			t.Errorf("priority %v queued as interactive %v", call.Priority, work.IsUserStarted)
		}
		return nil, stopped
	}
	r, err := reranking.New(shippedSource{}, open.open, queue, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, priority := range []connection.Priority{connection.PriorityBackground, connection.PriorityInteractive} {
		call.Priority = priority
		if _, err := r.Rerank(t.Context(), call, "q", []string{"d"}); !errors.Is(err, stopped) {
			t.Fatalf("priority %v: %v", priority, err)
		}
	}
	if got := len(open.opened[0].getCalls()); got != 0 {
		t.Fatalf("scored %d times without a turn", got)
	}
}

type dynamicSource struct {
	mu    sync.Mutex
	files []profilefiles.File
	err   error
}

func (s *dynamicSource) Load(report func(file string, err error)) (*profile.Profiles, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	table, err := profilefiles.GetShippedProfiles()
	if err != nil {
		return nil, err
	}
	return profilefiles.WithUserProfiles(table, "/data/profiles", s.files, report), nil
}

func TestRerankReloadsWhenProfileFilesChange(t *testing.T) {
	src := &dynamicSource{
		files: []profilefiles.File{{
			Path: "m.json",
			Data: []byte(`{"id":"owner/dyn","maxTokens":256,"onnxFile":"m.onnx","dependencies":{"m.onnx":"d1","tokenizer.json":"t1"},"sha256":{"m.onnx":"s1"}}`),
		}},
	}
	open := newOpener()
	r, err := reranking.New(src, open.open, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})

	if _, err := r.Rerank(t.Context(), callFor("owner/dyn"), "q", []string{"d"}); err != nil {
		t.Fatal(err)
	}
	src.mu.Lock()
	src.files = []profilefiles.File{{
		Path: "m.json",
		Data: []byte(`{"id":"owner/dyn","maxTokens":256,"onnxFile":"m.onnx","dependencies":{"m.onnx":"d2","tokenizer.json":"t1"},"sha256":{"m.onnx":"s1"}}`),
	}}
	src.mu.Unlock()
	if _, err := r.Rerank(t.Context(), callFor("owner/dyn"), "q", []string{"d"}); err != nil {
		t.Fatal(err)
	}
	src.mu.Lock()
	src.files = []profilefiles.File{{
		Path: "m.json",
		Data: []byte(`{"id":"owner/dyn","maxTokens":256,"onnxFile":"m.onnx","dependencies":{"m.onnx":"d2","tokenizer.json":"t1"},"sha256":{"m.onnx":"s2"}}`),
	}}
	src.mu.Unlock()
	if _, err := r.Rerank(t.Context(), callFor("owner/dyn"), "q", []string{"d"}); err != nil {
		t.Fatal(err)
	}
	if got := len(open.getScorers()); got != 3 {
		t.Errorf("opened %d models, want 3 after dependency and sha256 changes", got)
	}
}

func TestRerankAfterCloseReturnsTryNext(t *testing.T) {
	synctest.Test(t, checkRerankAfterClose)
}

func checkRerankAfterClose(t *testing.T) {
	open := newOpener()
	r, err := reranking.New(shippedSource{}, open.open, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	_, err = r.Rerank(t.Context(), callFor(""), "q", []string{"d"})
	checkFailure(t, err, true, connection.ReasonUnavailable)
	if err := r.Close(); err != nil {
		t.Fatalf("Close after a rejected request: %v", err)
	}
	if got := len(open.getScorers()); got != 0 {
		t.Errorf("opened %d models after Close", got)
	}
}

type watchDoneCtx struct {
	context.Context
	onDone func()
}

func (w watchDoneCtx) Done() <-chan struct{} {
	w.onDone()
	return w.Context.Done()
}

func TestRerankOtherModelIgnoresFailedLoad(t *testing.T) {
	synctest.Test(t, checkOtherModelAfterFailedLoad)
}

func checkOtherModelAfterFailedLoad(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	openFn := func(_ context.Context, p profile.Profile) (ports.Scorer, error) {
		if p.ID == gteID {
			started <- struct{}{}
			<-release
			return nil, errors.New("gte failed")
		}
		return &fakeScorer{profile: p, score: scoreByLength}, nil
	}
	r, err := reranking.New(shippedSource{}, openFn, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})

	gteErr := make(chan error, 1)
	go func() {
		_, err := r.Rerank(t.Context(), callFor(gteID), "q", []string{"d"})
		gteErr <- err
	}()
	select {
	case <-started:
	case <-time.After(waitLimit):
		t.Fatal("gte load did not start")
	}

	bgeWaiting := make(chan struct{})
	bgeCtx := watchDoneCtx{Context: t.Context(), onDone: sync.OnceFunc(func() { close(bgeWaiting) })}
	bgeErr := make(chan error, 1)
	go func() {
		_, err := r.Rerank(bgeCtx, callFor(bgeID), "q", []string{"d"})
		bgeErr <- err
	}()
	select {
	case <-bgeWaiting:
	case <-time.After(waitLimit):
		t.Fatal("bge call did not wait on active load")
	}
	close(release)

	select {
	case err := <-gteErr:
		checkFailure(t, err, true, connection.ReasonUnavailable)
	case <-time.After(waitLimit):
		t.Fatal("gte call did not return")
	}
	select {
	case err := <-bgeErr:
		if err != nil {
			t.Fatalf("bge call failed after gte load error: %v", err)
		}
	case <-time.After(waitLimit):
		t.Fatal("bge call did not return")
	}
}

func TestConcurrentRerankSharesActiveLoad(t *testing.T) {
	synctest.Test(t, checkConcurrentCallsShareLoad)
}

func checkConcurrentCallsShareLoad(t *testing.T) {
	open := newOpener()
	open.started = make(chan context.Context, 4)
	open.release = make(chan struct{})
	r := newRerankingUseCase(t, open, &reports{})

	firstErr := make(chan error, 1)
	go func() {
		_, err := r.Rerank(t.Context(), callFor(bgeID), "q", []string{"d"})
		firstErr <- err
	}()
	select {
	case <-open.started:
	case <-time.After(waitLimit):
		t.Fatal("load did not start")
	}

	secondWaiting := make(chan struct{})
	secondCtx := watchDoneCtx{Context: t.Context(), onDone: sync.OnceFunc(func() { close(secondWaiting) })}
	secondErr := make(chan error, 1)
	go func() {
		_, err := r.Rerank(secondCtx, callFor(bgeID), "q", []string{"d"})
		secondErr <- err
	}()
	select {
	case <-secondWaiting:
	case <-time.After(waitLimit):
		t.Fatal("second call did not wait on active load")
	}
	close(open.release)

	for _, ch := range []chan error{firstErr, secondErr} {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("concurrent Rerank: %v", err)
			}
		case <-time.After(waitLimit):
			t.Fatal("concurrent Rerank timed out")
		}
	}
	if got := len(open.getScorers()); got != 1 {
		t.Errorf("opened %d models for concurrent calls, want 1", got)
	}
}

func TestCloseCancelsAndWaitsForActiveLoad(t *testing.T) {
	synctest.Test(t, checkCloseCancelsLoad)
}

func checkCloseCancelsLoad(t *testing.T) {
	started := make(chan struct{}, 1)
	var finished atomic.Bool
	var ctxCanceled atomic.Bool
	openFn := func(ctx context.Context, _ profile.Profile) (ports.Scorer, error) {
		started <- struct{}{}
		<-ctx.Done()
		ctxCanceled.Store(errors.Is(ctx.Err(), context.Canceled))
		finished.Store(true)
		return nil, ctx.Err()
	}
	r, err := reranking.New(shippedSource{}, openFn, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}

	callErr := make(chan error, 1)
	go func() {
		_, err := r.Rerank(t.Context(), callFor(bgeID), "q", []string{"d"})
		callErr <- err
	}()
	select {
	case <-started:
	case <-time.After(waitLimit):
		t.Fatal("load did not start")
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !finished.Load() {
		t.Error("Close returned before active load finished")
	}
	if !ctxCanceled.Load() {
		t.Error("Close did not cancel the load context")
	}
	select {
	case err := <-callErr:
		if err == nil {
			t.Error("the blocked call scored after Close, want an error")
		}
	case <-time.After(waitLimit):
		t.Fatal("blocked call did not return after Close")
	}
}

type failingCloseScorer struct {
	fakeScorer
	closeErr error
}

func (f *failingCloseScorer) Close() error {
	if err := f.fakeScorer.Close(); err != nil && f.closeErr == nil {
		return err
	}
	return f.closeErr
}

func TestModelSwitchReportsCloseError(t *testing.T) {
	report := &reports{}
	openFn := func(_ context.Context, p profile.Profile) (ports.Scorer, error) {
		var closeErr error
		if p.ID == gteID {
			closeErr = errors.New("close failed")
		}
		return &failingCloseScorer{
			fakeScorer: fakeScorer{profile: p, score: scoreByLength},
			closeErr:   closeErr,
		}, nil
	}
	r, err := reranking.New(shippedSource{}, openFn, grantTurn, report.report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := r.Rerank(t.Context(), callFor(gteID), "q", []string{"d"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Rerank(t.Context(), callFor(bgeID), "q", []string{"d"}); err != nil {
		t.Fatal(err)
	}
	texts := report.getTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "close the model") || !strings.Contains(texts[0], "close failed") {
		t.Errorf("reported %v, want close the model error", texts)
	}
}

func TestRerankJoinsTurnReleaseError(t *testing.T) {
	releaseErr := errors.New("release failed")
	queue := func(context.Context, host.Work) (host.Turn, error) {
		return stubTurn{err: releaseErr}, nil
	}
	open := newOpener()
	r, err := reranking.New(shippedSource{}, open.open, queue, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	_, err = r.Rerank(t.Context(), callFor(""), "q", []string{"d"})
	if !errors.Is(err, releaseErr) {
		t.Errorf("error = %v, want %v", err, releaseErr)
	}
}

type errorScorer struct {
	err    error
	onCall func()
}

func (e *errorScorer) ScorePairs(context.Context, string, []string) ([]float32, error) {
	if e.onCall != nil {
		e.onCall()
	}
	return nil, e.err
}

func (e *errorScorer) Close() error { return nil }

func TestRerankReportsScorerErrorAndCancel(t *testing.T) {
	report := &reports{}
	scorerErr := errors.New("inference crash")
	openFn := func(context.Context, profile.Profile) (ports.Scorer, error) {
		return &errorScorer{err: scorerErr}, nil
	}
	r, err := reranking.New(shippedSource{}, openFn, grantTurn, report.report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	_, err = r.Rerank(t.Context(), callFor(""), "q", []string{"a", "b"})
	checkFailure(t, err, true, connection.ReasonUnavailable)
	texts := report.getTexts()
	if len(texts) != 1 || !strings.Contains(texts[0], "inference crash") {
		t.Errorf("reported %v, want inference crash", texts)
	}

	ctx, cancel := context.WithCancel(t.Context())
	openCancel := func(context.Context, profile.Profile) (ports.Scorer, error) {
		return &errorScorer{err: errors.New("aborted"), onCall: cancel}, nil
	}
	rc, err := reranking.New(shippedSource{}, openCancel, grantTurn, (&reports{}).report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rc.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := rc.Rerank(ctx, callFor(""), "q", []string{"a"}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled during scoring: err = %v, want context.Canceled", err)
	}
}

func TestProfileSourceFailureAfterInit(t *testing.T) {
	src := &dynamicSource{}
	report := &reports{}
	r, err := reranking.New(src, newOpener().open, grantTurn, report.report)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	src.mu.Lock()
	src.err = errors.New("disk unreadable")
	src.mu.Unlock()

	_, err = r.Rerank(t.Context(), callFor(""), "q", []string{"a"})
	checkFailure(t, err, true, connection.ReasonUnavailable)
	if texts := report.getTexts(); len(texts) != 1 || !strings.Contains(texts[0], "profiles") {
		t.Errorf("reported %v, want profiles error", texts)
	}

	_, err = r.ListModels(t.Context(), callFor(""), connection.OptionsQuery{})
	checkFailure(t, err, true, connection.ReasonUnavailable)
}

func TestListModelsAndDetectCanceledContext(t *testing.T) {
	r := newRerankingUseCase(t, newOpener(), &reports{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := r.ListModels(ctx, callFor(""), connection.OptionsQuery{}); !errors.Is(err, context.Canceled) {
		t.Errorf("ListModels canceled: err = %v, want context.Canceled", err)
	}
	if _, err := r.DetectConnections(ctx, connection.Call{Type: "local-reranker"}); !errors.Is(err, context.Canceled) {
		t.Errorf("DetectConnections canceled: err = %v, want context.Canceled", err)
	}
}
