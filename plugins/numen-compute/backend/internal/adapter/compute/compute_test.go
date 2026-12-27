package compute_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

const token = "session-1"

func newServerAndAddress(t *testing.T) (*compute.Server, *fakecompute.Server, string) {
	t.Helper()
	fake := fakecompute.New()
	listener := httptest.NewServer(fake)
	t.Cleanup(listener.Close)
	return compute.New(http.DefaultClient), fake, listener.URL
}

func TestEmbedTextsSendsTheModelAndTheTextsAndReturnsTheVectorsInOrder(t *testing.T) {
	server, fake, address := newServerAndAddress(t)

	vectors, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"query: tide", "query: moon"}})

	if err != nil || vectors.Model != fakecompute.Model || len(vectors.Vectors) != 2 || len(vectors.Vectors[0]) != fakecompute.Dimensions {
		t.Fatalf("vectors = %+v, %v", vectors, err)
	}
	if slices.Equal(vectors.Vectors[0], vectors.Vectors[1]) {
		t.Error("two texts got one vector")
	}
	sent := fake.ListEmbedRequests()
	if len(sent) != 1 || sent[0].Model != fakecompute.Model || !slices.Equal(sent[0].Input, []string{"query: tide", "query: moon"}) {
		t.Errorf("the server got %+v", sent)
	}
}

func TestEmbedTextsReturnsErrUnauthenticatedAndLimitReachedError(t *testing.T) {
	server, fake, address := newServerAndAddress(t)
	fake.AnswerUnauthorized(fakecompute.EmbeddingsPath)
	fake.SetLimitCode(fakecompute.LimitReached)
	batch := embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}}

	_, refused := server.EmbedTexts(t.Context(), address, token, batch)
	_, overLimit := server.EmbedTexts(t.Context(), address, token, batch)

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("an answer 401 gave %v, want ErrUnauthenticated", refused)
	}
	limit, isLimit := errors.AsType[session.LimitReachedError](overLimit)
	if !isLimit || !limit.Until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("a call over the limit gave %v, want a LimitReachedError until the end of the limit", overLimit)
	}
}

func TestEmbedTextsReturnsErrUnreachableForAFailureOrA429WithoutResetAt(t *testing.T) {
	rateLimited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(rateLimited.Close)
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(failing.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	for _, address := range []string{failing.URL, closed.URL, rateLimited.URL} {
		server := compute.New(http.DefaultClient)

		_, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}})

		if !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s gave %v, want ErrUnreachable", address, err)
		}
	}
}

func TestAnAnswerWithoutAVectorForEachTextIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"data":[{"index":0,"embedding":[1]}]}`,
		`{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[2]}]}`,
		`{"data":[{"index":2,"embedding":[1]},{"index":0,"embedding":[2]}]}`,
		`{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[2]}]}`,
		`not json`,
	} {
		answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write([]byte(body)); err != nil {
				t.Error(err)
			}
		}))
		server := compute.New(http.DefaultClient)

		vectors, err := server.EmbedTexts(t.Context(), answering.URL, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"a", "b"}})
		answering.Close()

		if err == nil {
			t.Errorf("%s gave %+v, want an error", body, vectors)
		}
	}
}

func TestTheVectorsFollowTheIndexOfTheAnswer(t *testing.T) {
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(`{"model":"m","data":[{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}]}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	server := compute.New(http.DefaultClient)

	vectors, err := server.EmbedTexts(t.Context(), answering.URL, token, embedding.Batch{Model: "m", Texts: []string{"a", "b"}})

	if err != nil || vectors.Vectors[0][0] != 1 || vectors.Vectors[1][0] != 2 {
		t.Errorf("vectors = %+v, %v, want them in the order of the index", vectors, err)
	}
}

func TestAnAddressInClearTextToAnotherHostSendsNothing(t *testing.T) {
	for _, address := range []string{"http://compute.example.org", "", "ftp://localhost"} {
		server := compute.New(http.DefaultClient)

		_, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}})

		if !errors.Is(err, session.ErrInsecureAddress) {
			t.Errorf("%q gave %v, want ErrInsecureAddress", address, err)
		}
	}
}

// answerLimit is the most bytes of an answer that are read.
const answerLimit = 64 << 20

// endpoint is one call of the Compute server and an answer it takes.
type endpoint struct {
	name  string
	valid string
	call  func(ctx context.Context, server *compute.Server, address string) error
}

func listEndpoints() []endpoint {
	return []endpoint{
		{
			name: "embeddings", valid: `{"model":"m","data":[{"index":0,"embedding":[0.5]}]}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.EmbedTexts(ctx, address, token, embedding.Batch{Model: "m", Texts: []string{"passage: tide"}})
				return err
			},
		},
		{
			name: "models", valid: `{"data":[{"id":"example/heron","name":"Heron"}]}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.ListModels(ctx, address, token)
				return err
			},
		},
		{
			name: "usage", valid: `{"used_percent":42,"reset_at":"2027-01-13T21:38:47Z"}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.GetUsage(ctx, address, token)
				return err
			},
		},
		{
			name: "listen", valid: `{"results":{"utterances":[{"start":0.5,"end":1,"transcript":"Low tide."}]}}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.TranscribeRecording(ctx, address, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg"})
				return err
			},
		},
	}
}

func answerWith(t *testing.T, status int, body string) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func answerShortOfContentLength(t *testing.T, status int, body string) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+10))
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func padJSONToLength(t *testing.T, object string, length int) string {
	t.Helper()
	if length < len(object) {
		t.Fatalf("the object has %d bytes, more than %d", len(object), length)
	}
	return object[:len(object)-1] + strings.Repeat(" ", length-len(object)) + "}"
}

func TestEveryCallRefusesAnAddressThatWouldSendTheSessionInClearText(t *testing.T) {
	server := compute.New(http.DefaultClient)
	calls := append(listEndpoints(), chatEndpoint(), endpoint{name: "recognition", valid: "", call: func(ctx context.Context, server *compute.Server, address string) error {
		_, err := server.OpenListen(ctx, address, token, dictation.Stream{Format: "audio/ogg", Language: ""})
		return err
	}})
	for _, one := range calls {
		for _, address := range []string{"http://compute.example.org", "ftp://localhost", "http://[::1"} {
			if err := one.call(t.Context(), server, address); !errors.Is(err, session.ErrInsecureAddress) {
				t.Errorf("%s at %q: err = %v, want ErrInsecureAddress", one.name, address, err)
			}
		}
	}
}

func TestEveryCallReadsTheAnswerOfA299AndRefusesA300(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		if err := one.call(t.Context(), server, answerWith(t, 299, one.valid)); err != nil {
			t.Errorf("%s: a 299 gave %v, want its answer", one.name, err)
		}
		err := one.call(t.Context(), server, answerWith(t, http.StatusMultipleChoices, one.valid))
		if err == nil || !strings.Contains(err.Error(), "answered 300") {
			t.Errorf("%s: a 300 gave %v, want the status", one.name, err)
		}
	}
}

func TestEveryCallReturnsErrUnreachableForAClosedServer(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		if err := one.call(t.Context(), server, gone.URL); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", one.name, err)
		}
	}
}

func TestEveryCallReturnsErrUnreachableForAShortAnswer(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range listEndpoints() {
		if err := one.call(t.Context(), server, answerShortOfContentLength(t, http.StatusOK, one.valid)); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", one.name, err)
		}
	}
}

func TestEveryCallReturnsTheCancelOfItsContextAndNoUnreachable(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		err := one.call(ctx, server, answerWith(t, http.StatusOK, one.valid))

		if !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want the cancel alone", one.name, err)
		}
	}
}

func TestEveryAnswerOfTheLimitIsReadAndOneByteMoreIsRefused(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range listEndpoints() {
		whole := padJSONToLength(t, one.valid, answerLimit)
		if err := one.call(t.Context(), server, answerWith(t, http.StatusOK, whole)); err != nil {
			t.Errorf("%s: an answer of the limit gave %v, want it read", one.name, err)
		}
		err := one.call(t.Context(), server, answerWith(t, http.StatusOK, whole+" "))
		if err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: an answer of the limit and one byte gave %v, want it refused", one.name, err)
		}
	}
}

func TestEveryCallSendsTheSessionAndItsMediaTypes(t *testing.T) {
	want := map[string][3]string{
		"embeddings": {"application/json", "application/json", "Bearer " + token},
		"models":     {"application/json", "", "Bearer " + token},
		"usage":      {"application/json", "", "Bearer " + token},
		"listen":     {"application/json", "audio/ogg", "Bearer " + token},
		"chat":       {"text/event-stream", "application/json", "Bearer " + token},
	}
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		var got [3]string
		answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = [3]string{r.Header.Get("Accept"), r.Header.Get("Content-Type"), r.Header.Get("Authorization")}
			if _, err := w.Write([]byte(one.valid)); err != nil {
				t.Error(err)
			}
		}))

		err := one.call(t.Context(), server, answering.URL)
		answering.Close()

		if err != nil || got != want[one.name] {
			t.Errorf("%s: headers %q, err = %v, want %q", one.name, got, err, want[one.name])
		}
	}
}

func embedAt(t *testing.T, address string) error {
	t.Helper()
	_, err := compute.New(http.DefaultClient).EmbedTexts(t.Context(), address, token, embedding.Batch{Model: "m", Texts: []string{"passage: tide"}})
	return err
}

func TestAnErrorStatusOfTheServerIsReadAsItsError(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		if err := embedAt(t, answerWith(t, status, `{}`)); !errors.Is(err, session.ErrUnauthenticated) {
			t.Errorf("%d: err = %v, want ErrUnauthenticated", status, err)
		}
	}
	for _, status := range []int{http.StatusInternalServerError, http.StatusBadGateway} {
		if err := embedAt(t, answerWith(t, status, `{}`)); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%d: err = %v, want ErrUnreachable", status, err)
		}
	}
	err := embedAt(t, answerWith(t, http.StatusNotFound, `{}`))
	if err == nil || errors.Is(err, session.ErrUnreachable) || errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("404: err = %v, want the status alone", err)
	}
}

func TestAModelOutsideThePlanIsNotARefusedSession(t *testing.T) {
	err := embedAt(t, answerWith(t, http.StatusForbidden, `{"error":{"code":"MODEL_NOT_IN_PLAN","message":"the model is not in the plan of the account"}}`))

	if !errors.Is(err, session.ErrModelNotInPlan) || errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("err = %v, want ErrModelNotInPlan alone", err)
	}
}

func TestTheCodeOfA429TellsTheMonthlyLimitFromThePausedFreeUse(t *testing.T) {
	for code, isFreeUsePaused := range map[string]bool{"LIMIT_REACHED": false, "FREE_POOL_EXHAUSTED": true} {
		err := embedAt(t, answerWith(t, http.StatusTooManyRequests, `{"error":{"code":"`+code+`","message":"no more calls"},"reset_at":"2027-01-01T00:00:00Z"}`))

		want := session.LimitReachedError{Until: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), IsFreeUsePaused: isFreeUsePaused}
		if limit, isLimit := errors.AsType[session.LimitReachedError](err); !isLimit || limit != want {
			t.Errorf("%s gave %+v, want %+v", code, err, want)
		}
	}
}

const resetAt = `{"reset_at":"2027-01-01T00:00:00Z"}`

func TestALimitIsReadFromA429BodyOfUpTo64KiB(t *testing.T) {
	err := embedAt(t, answerWith(t, http.StatusTooManyRequests, padJSONToLength(t, resetAt, 64<<10)))

	limit, isLimit := errors.AsType[session.LimitReachedError](err)
	if !isLimit || !limit.Until.Equal(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a refusal of 64 KiB gave %v, want the limit until 2027", err)
	}
	for name, address := range map[string]string{
		"64 KiB and a byte": answerWith(t, http.StatusTooManyRequests, padJSONToLength(t, resetAt, 64<<10+1)),
		"cut short":         answerShortOfContentLength(t, http.StatusTooManyRequests, resetAt),
		"no reset_at":       answerWith(t, http.StatusTooManyRequests, `{"reset_at":"0001-01-01T00:00:00Z"}`),
	} {
		if err := embedAt(t, address); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", name, err)
		}
	}
}

func TestAnAnswerWithAVectorOutOfItsPlaceIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"data":[{"index":-1,"embedding":[1]}]}`,
		`{"data":[{"index":1,"embedding":[1]}]}`,
	} {
		if err := embedAt(t, answerWith(t, http.StatusOK, body)); err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want the answer refused", body, err)
		}
	}
	if err := embedAt(t, answerWith(t, http.StatusOK, `{"data":[{"embedding":[1]}]}`)); err != nil {
		t.Errorf("a vector without index gave %v, want it taken in its place", err)
	}
}

func TestEveryCallReachesAServerOverHTTPS(t *testing.T) {
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		answering := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write([]byte(one.valid)); err != nil {
				t.Error(err)
			}
		}))

		err := one.call(t.Context(), compute.New(answering.Client()), answering.URL)
		answering.Close()

		if err != nil {
			t.Errorf("%s over https: %v", one.name, err)
		}
	}
}

func TestAnAnswerThatIsNoJSONIsRefusedAlsoForABatchWithoutTexts(t *testing.T) {
	address := answerWith(t, http.StatusOK, `not json`)

	_, err := compute.New(http.DefaultClient).EmbedTexts(t.Context(), address, token, embedding.Batch{Model: "m", Texts: nil})

	if err == nil || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("err = %v, want the answer refused", err)
	}
}
