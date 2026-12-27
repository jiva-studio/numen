package query_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type peatlessLinks struct {
	noteport.LinkQueries
}

func (*peatlessLinks) ResolveLinks(_ context.Context, _ domain.VaultID, _ string, targets []string) (map[string]domain.ResolvedLink, error) {
	found := map[string]domain.ResolvedLink{}
	for _, target := range targets {
		if target != "name://Peat" {
			found[target] = domain.ResolvedLink{To: target + ".md"}
		}
	}
	return found, nil
}

func TestResolveTextListsTheWikilinksOfTheTextOnceEach(t *testing.T) {
	index := &peatlessLinks{}
	text := "Like [[Compost|the heap]], [[Compost|the heap]] and [[Compost]], unlike [[Peat]] or [[Mulch#Layers]], not `[[]]` or `[[Code]]`.\n```\n[[Hidden]]\n```"

	got, err := query.NewResolveLinks(index).ResolveText(t.Context(), "v", "a.md", []string{"name://Compost", "name://Mulch"}, text)
	if err != nil {
		t.Fatal(err)
	}

	var raws, texts []string
	for _, link := range got.Links {
		raws = append(raws, link.Raw)
		texts = append(texts, link.Text)
	}
	if !slices.Equal(raws, []string{"[[Compost|the heap]]", "[[Compost]]", "[[Peat]]", "[[Mulch#Layers]]"}) ||
		!slices.Equal(texts, []string{"the heap", "Compost", "Peat", "Mulch#Layers"}) {
		t.Errorf("links %q with texts %q", raws, texts)
	}
	var listed []string
	for _, one := range got.Addresses {
		listed = append(listed, one.Address)
	}
	if !slices.Equal(listed, []string{"name://Compost", "name://Mulch"}) {
		t.Errorf("listed %q, want the requested addresses first, once each, and Peat omitted", listed)
	}
}

func TestResolveTextOfNoTextResolvesTheAddressesAsked(t *testing.T) {
	got, err := query.NewResolveLinks(&peatlessLinks{}).ResolveText(t.Context(), "v", "a.md", []string{"name://Mulch"}, "")
	if err != nil || len(got.Links) != 0 || len(got.Addresses) != 1 {
		t.Errorf("got %+v, %v", got, err)
	}
}
