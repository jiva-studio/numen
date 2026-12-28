package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/search"
)

type grantedTurn struct{}

func (grantedTurn) Release() error { return nil }

func (grantedTurn) WatchWaiting() <-chan struct{} { return nil }

func grantTurn(context.Context, host.Work) (host.Turn, error) { return grantedTurn{}, nil }

func noPlaces(string) (host.PlaceSearch, error) { return nil, errors.New("no host") }

func noHealth() (*health.Client, error) { return nil, hostcall.ErrNoHost }

func TestAModelThatHasNoProfileIsAFailedPrecondition(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "owner/model")
	hostHealth := healthtest.NewHost(t)
	openHealth := func() (*health.Client, error) {
		endpoint, err := hostcall.ReadVars(hostHealth.BuildVars(linkedToken))
		if err != nil {
			return nil, err
		}
		return health.NewClient(endpoint), nil
	}
	h := newHandler(newServer(profilefiles.Directory{}, nil, nil, grantTurn), noPlaces, sourcehealth.New(openHealth, console.Report))

	_, describeErr := h.Describe(t.Context())
	if !hasCode(describeErr, "failed_precondition") {
		t.Fatalf("Describe error %v, want FailedPrecondition", describeErr)
	}

	_, indexErr := h.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "text"}})
	_, searchErr := h.SearchChunks(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if !hasCode(indexErr, "failed_precondition") || !hasCode(searchErr, "failed_precondition") {
		t.Fatalf("IndexTexts error %v and SearchChunks error %v, want FailedPrecondition", indexErr, searchErr)
	}
	if items := hostHealth.List(); len(items) != 1 || items[0].Key != "source" {
		t.Fatalf("health items after embed failure = %+v, want one source item", items)
	}
}

func hasCode(err error, code string) bool {
	return err != nil && strings.HasPrefix(err.Error(), code+": ")
}

func TestSearchChunksMapsUnavailablePlaceToUnavailable(t *testing.T) {
	noHostErr := errors.New("no host")
	h := handler{
		search: search.NewChunks(
			func(_ context.Context, _ model.Role, _ []string) ([][]float32, error) {
				return [][]float32{{1, 2, 3}}, nil
			},
			func(string) (host.PlaceSearch, error) { return nil, noHostErr },
		),
	}

	_, err := h.SearchChunks(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if !hasCode(err, "unavailable") || !errors.Is(err, noHostErr) {
		t.Fatalf("SearchChunks error = %v, want Unavailable wrapping %v", err, noHostErr)
	}
}

func TestFormatHealthTextUppercasesAndTruncatesAt120Runes(t *testing.T) {
	if got := formatHealthText(""); got != "" {
		t.Fatalf("formatHealthText(\"\") = %q, want empty", got)
	}
	exact := "é" + strings.Repeat("b", 119)
	wantExact := "É" + strings.Repeat("b", 119)
	if got := formatHealthText(exact); got != wantExact {
		t.Fatalf("formatHealthText(120 runes) = %q (len %d), want %q", got, len([]rune(got)), wantExact)
	}
	over := "é" + strings.Repeat("b", 120)
	wantOver := "É" + strings.Repeat("b", 118) + "…"
	if got := formatHealthText(over); got != wantOver {
		t.Fatalf("formatHealthText(121 runes) = %q (len %d), want %q", got, len([]rune(got)), wantOver)
	}
}
