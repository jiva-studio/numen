package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
)

// nearestPlace is the index of the host as a search source asks it: it records the queries and answers
// the chunks it holds.
type nearestPlace struct {
	asked   []host.NearestQuery
	matches []host.NearestMatch
	err     error
}

func (p *nearestPlace) FindNearestChunks(_ context.Context, query host.NearestQuery) ([]host.NearestMatch, error) {
	p.asked = append(p.asked, query)
	return p.matches, p.err
}

func noPlaces(string) (host.PlaceSearch, error) { return nil, errors.New("no host") }

func noHealth() (*health.Client, error) { return nil, hostcall.ErrNoHost }

func TestAModelThatHasNoProfileIsAFailedPrecondition(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "owner/model")
	hostHealth := healthtest.NewHost(t)
	for name, value := range hostHealth.BuildVars(linkedToken) {
		t.Setenv(name, value)
	}
	h := newHandler(newServer(nil, engine.Fetch{}, hosttest.NewQueue().EnqueueWork, nil), noPlaces, sourcehealth.New(health.NewClientFromEnv, console.Report))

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

func TestGetHealthTextUppercasesAndTruncatesAt120Runes(t *testing.T) {
	if got := getHealthText(""); got != "" {
		t.Fatalf("getHealthText(\"\") = %q, want empty", got)
	}
	exact := "é" + strings.Repeat("b", 119)
	wantExact := "É" + strings.Repeat("b", 119)
	if got := getHealthText(exact); got != wantExact {
		t.Fatalf("getHealthText(120 runes) = %q (len %d), want %q", got, len([]rune(got)), wantExact)
	}
	over := "é" + strings.Repeat("b", 120)
	wantOver := "É" + strings.Repeat("b", 118) + "…"
	if got := getHealthText(over); got != wantOver {
		t.Fatalf("getHealthText(121 runes) = %q (len %d), want %q", got, len([]rune(got)), wantOver)
	}
}
