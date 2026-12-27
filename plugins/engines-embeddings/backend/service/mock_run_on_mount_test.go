//go:build numen_debug

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/hostmodel"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
)

func mountMockPlugin(t *testing.T, openHoldMilliseconds string) (http.Handler, *server.Server) {
	t.Helper()
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	t.Setenv("NUMEN_TEST_MOCK_OPEN_HOLD_MS", openHoldMilliseconds)
	var mounted *server.Server
	handler, err := server.NewLinkedHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": linkedToken}, func(s *server.Server) error {
		mounted = s
		return mount(s, grantTurn, hostmodel.OpenFromHost(s.GetHostEndpoint, clock.System{}), getPlaces(s.GetHostEndpoint), getHealth(s.GetHostEndpoint))
	})
	if err != nil {
		t.Fatalf("NewLinkedHandler: %v", err)
	}
	return handler, mounted
}

func configureLocal(t *testing.T, handler http.Handler) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://plugin/numen.v1.PluginLifecycleService/Configure", strings.NewReader(`{"config":{"source":"local"}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+linkedToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Configure status = %d, want 200", rec.Code)
	}
}

func embedQuery(t *testing.T, handler http.Handler, within time.Duration) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), within)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://plugin/numen.v1.SearchSourceService/EmbedQueries", strings.NewReader(`{"queries":["boat"]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+linkedToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Code
}

func TestConfiguringThePluginDoesNotLoadTheModel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, mounted := mountMockPlugin(t, "60000")
		configureLocal(t, handler)
		synctest.Wait()

		if code := embedQuery(t, handler, 10*time.Millisecond); code == http.StatusOK {
			t.Error("the first embed after Configure found the model already loaded")
		}

		if err := mounted.Close(); err != nil {
			t.Errorf("mounted.Close: %v", err)
		}
	})
}

func TestTheModelLoadsOnTheFirstEmbed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler, mounted := mountMockPlugin(t, "200")
		t.Cleanup(func() {
			if err := mounted.Close(); err != nil {
				t.Errorf("mounted.Close: %v", err)
			}
		})
		configureLocal(t, handler)
		synctest.Wait()

		const loadTime = 200 * time.Millisecond
		codes := make(chan int, 1)
		go func() { codes <- embedQuery(t, handler, time.Minute) }()

		time.Sleep(loadTime - time.Millisecond)
		synctest.Wait()
		select {
		case code := <-codes:
			t.Fatalf("the first embed returned %d before the %v the model takes to load", code, loadTime)
		default:
		}

		time.Sleep(time.Millisecond)
		synctest.Wait()
		select {
		case code := <-codes:
			if code != http.StatusOK {
				t.Fatalf("EmbedQueries status = %d, want 200", code)
			}
		default:
			t.Fatal("the first embed did not return after the model loaded")
		}
	})
}

func TestTheHandlerDescribesAndIndexesWithTheModelTheEnvironmentNames(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	h := newHandler(newServer(profilefiles.Directory{}, nil, nil, grantTurn), noPlaces, sourcehealth.New(noHealth, console.Report))

	described, err := h.Describe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	vectors, err := h.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "boat"}, {ChunkID: "2", Text: "ferry"}})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(described.Recipe, "mock|") || len(vectors) != 2 || len(vectors[0]) != int(described.Width) {
		t.Fatalf("description %+v with %d vectors", described, len(vectors))
	}
	if slices.Equal(vectors[0], make([]float32, len(vectors[0]))) || !slices.Equal(vectors[0], vectors[1]) {
		t.Fatalf("expected non-zero matching concept vectors for boat and ferry")
	}
}

func TestASearchReturnsTheChunksOfThePlaceItNames(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	place := &nearestPlace{matches: []host.NearestMatch{{ChunkID: "41", Similarity: 0.8}, {ChunkID: "7", Similarity: 0.5}}}
	var vaults []string
	h := newHandler(newServer(profilefiles.Directory{}, nil, nil, grantTurn), func(vaultID string) (host.PlaceSearch, error) {
		vaults = append(vaults, vaultID)
		return place, nil
	}, sourcehealth.New(noHealth, console.Report))
	at := searchsource.Place{VaultID: "01PHYSICS", Recipe: "mock|r"}

	found, err := h.SearchChunks(t.Context(), at, searchsource.Query{Text: "entropy"})

	want := []searchsource.Match{{ChunkID: "41", Score: 0.8}, {ChunkID: "7", Score: 0.5}}
	if err != nil || !slices.Equal(found, want) || !slices.Equal(vaults, []string{"01PHYSICS"}) {
		t.Fatalf("found %v (%v) in vaults %v, want %v in 01PHYSICS", found, err, vaults, want)
	}
	place.err = errors.New("index broken")
	if _, err := h.SearchChunks(t.Context(), at, searchsource.Query{Text: "entropy"}); !errors.Is(err, place.err) {
		t.Errorf("a search of a broken index returned %v, want %v", err, place.err)
	}
}

// nearestPlace is the index of the host: it returns its matches or its error.
type nearestPlace struct {
	matches []host.NearestMatch
	err     error
}

func (p *nearestPlace) FindNearestChunks(context.Context, host.NearestQuery) ([]host.NearestMatch, error) {
	return p.matches, p.err
}
