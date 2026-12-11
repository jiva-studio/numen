package search_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/search"
)

type nearestPlace struct {
	asked   []host.NearestQuery
	matches []host.NearestMatch
	err     error
}

func (p *nearestPlace) FindNearestChunks(_ context.Context, query host.NearestQuery) ([]host.NearestMatch, error) {
	p.asked = append(p.asked, query)
	return p.matches, p.err
}

type embedder struct {
	roles   []model.Role
	answers [][]float32
	err     error
}

func (e *embedder) EmbedTexts(_ context.Context, role model.Role, texts []string) ([][]float32, error) {
	e.roles = append(e.roles, role)
	if e.err != nil || e.answers != nil {
		return e.answers, e.err
	}
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = []float32{1, 2, 3}
	}
	return out, nil
}

func openOne(place *nearestPlace, vaults *[]string) func(string) (host.PlaceSearch, error) {
	return func(vaultID string) (host.PlaceSearch, error) {
		*vaults = append(*vaults, vaultID)
		return place, nil
	}
}

func TestASearchAsksThePlaceWithTheVectorOfTheQueryAndAnswersItsChunks(t *testing.T) {
	place := &nearestPlace{matches: []host.NearestMatch{{ChunkID: "41", Similarity: 0.8}, {ChunkID: "7", Similarity: 0.5}}}
	var vaults []string
	m := &embedder{}
	u := search.NewChunks(m.EmbedTexts, openOne(place, &vaults))

	query := searchsource.Query{Text: "entropy", Limit: 5, Kinds: []string{"file", "note"}, PathPrefix: "books/", Floor: 0.4}
	found, err := u.Execute(t.Context(), searchsource.Place{VaultID: "01PHYSICS", Recipe: "r"}, query)
	if err != nil {
		t.Fatal(err)
	}

	want := []searchsource.Match{{ChunkID: "41", Score: 0.8}, {ChunkID: "7", Score: 0.5}}
	if !slices.Equal(found, want) || !slices.Equal(vaults, []string{"01PHYSICS"}) {
		t.Fatalf("found %v in vaults %v, want %v in 01PHYSICS", found, vaults, want)
	}
	asked := place.asked[0]
	if asked.Recipe != "r" || asked.Limit != 5 || asked.Floor != 0.4 || asked.PathPrefix != "books/" ||
		!slices.Equal(asked.Kinds, []hostdomain.SourceKind{"file", "note"}) || !slices.Equal(asked.Vector, []float32{1, 2, 3}) {
		t.Errorf("the place was asked %+v", asked)
	}
	if !slices.Equal(m.roles, []model.Role{model.RoleQuery}) {
		t.Errorf("the query was embedded as %v, want a query", m.roles)
	}
}

func TestTheSameQueryOfARecipeIsEmbeddedOnce(t *testing.T) {
	var vaults []string
	m := &embedder{}
	u := search.NewChunks(m.EmbedTexts, openOne(&nearestPlace{}, &vaults))
	at := searchsource.Place{VaultID: "V", Recipe: "r"}

	for range 2 {
		if _, err := u.Execute(t.Context(), at, searchsource.Query{Text: "entropy"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "other"}, searchsource.Query{Text: "entropy"}); err != nil {
		t.Fatal(err)
	}

	if len(m.roles) != 2 {
		t.Errorf("the model embedded %d times, want 2: once per recipe", len(m.roles))
	}
}

func TestAPlaceThatFailsFailsTheSearchAndTheQueryStaysCached(t *testing.T) {
	wantErr := errors.New("index broken")
	var vaults []string
	m := &embedder{}
	place := &nearestPlace{err: wantErr}
	u := search.NewChunks(m.EmbedTexts, openOne(place, &vaults))

	_, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	place.err = nil
	if _, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"}); err != nil {
		t.Fatal(err)
	}
	if len(m.roles) != 1 {
		t.Errorf("the model embedded %d times, want 1", len(m.roles))
	}
}

func TestAPlaceThatCannotBeOpenedIsUnavailable(t *testing.T) {
	noHostErr := errors.New("no host")
	u := search.NewChunks((&embedder{}).EmbedTexts, func(string) (host.PlaceSearch, error) { return nil, noHostErr })

	_, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if !errors.Is(err, search.ErrPlaceUnavailable) || !errors.Is(err, noHostErr) {
		t.Fatalf("error = %v, want %v wrapping %v", err, search.ErrPlaceUnavailable, noHostErr)
	}
}

func TestAModelThatAnswersNotOneVectorForOneQueryFailsTheSearch(t *testing.T) {
	var vaults []string
	m := &embedder{answers: [][]float32{{1}, {2}}}
	u := search.NewChunks(m.EmbedTexts, openOne(&nearestPlace{}, &vaults))

	_, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})

	if err == nil || len(vaults) != 0 {
		t.Fatalf("error = %v, places opened %v, want a failure before the place", err, vaults)
	}
}

func TestAFailedEmbeddingFailsTheSearchAndIsNotCached(t *testing.T) {
	wantErr := errors.New("model down")
	var vaults []string
	m := &embedder{err: wantErr}
	u := search.NewChunks(m.EmbedTexts, openOne(&nearestPlace{}, &vaults))

	_, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	m.err = nil
	if _, err := u.Execute(t.Context(), searchsource.Place{VaultID: "V", Recipe: "r"}, searchsource.Query{Text: "q"}); err != nil {
		t.Fatal(err)
	}
	if len(m.roles) != 2 {
		t.Errorf("the model embedded %d times, want 2", len(m.roles))
	}
}
