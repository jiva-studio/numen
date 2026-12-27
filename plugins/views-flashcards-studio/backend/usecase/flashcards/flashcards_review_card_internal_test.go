package flashcards

import (
	"container/list"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
)

func TestReviewCardInternalsAndCache(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	errBoom := errors.New("boom")

	rc0 := NewListReviewCards(nil, nil, cards.NewRead(nil, nil))
	if rc0.Cores != 0 || rc0.MaxCards != 0 || rc0.cache == nil || rc0.cache.total != 0 || rc0.cache.epoch != 0 {
		t.Fatalf("unexpected initial ListReviewCards: %+v", rc0)
	}
	if rc0.getCardLimit() != 1<<18 {
		t.Fatalf("expected defaultCachedCards 1<<18, got %d", rc0.getCardLimit())
	}
	rcLimit1 := rc0
	rcLimit1.MaxCards = 1
	if rcLimit1.getCardLimit() != 1 {
		t.Fatalf("expected MaxCards=1 from getCardLimit, got %d", rcLimit1.getCardLimit())
	}

	if _, err := NewListReviewCards(nil, stubNoteQueries{hasErr: errBoom}, cards.NewRead(nil, nil)).GetDeckPaths(ctx, v); !errors.Is(err, errBoom) {
		t.Fatalf("expected Has error in GetDeckPaths, got %v", err)
	}

	// Test nil reviewCardCache methods.
	var nilCache *reviewCardCache
	if nilCache.begin() != 0 {
		t.Fatalf("expected 0 from nilCache.begin()")
	}
	if dc, ok := nilCache.get(deckKey{}); ok || dc.deck.Size != 0 {
		t.Fatalf("expected zero deckCards and false from nilCache.get, got %+v, %v", dc, ok)
	}
	nilCache.put(0, deckKey{}, deckCards{}, 10)
	nilCache.drop(deckKey{})
	nilCache.keep("v1", nil)
	nilCache.invalidate("v1", nil)
	nilCache.invalidateAll()

	// Test non-nil reviewCardCache: begin, get miss, put epoch mismatch, put len == limit vs len > limit,
	// drop, keep across vaults, invalidate epoch++ and vault check, invalidateAll resetting epoch, order, and total.
	c := newCardCache()
	if dc, ok := c.get(deckKey{vault: "v1", path: "miss.md"}); ok || dc.deck.Size != 0 {
		t.Fatalf("expected zero deckCards and false on cache miss, got %+v, %v", dc, ok)
	}
	c.epoch = 3
	if c.begin() != 3 {
		t.Fatalf("expected begin() == 3, got %d", c.begin())
	}
	key1 := deckKey{vault: "v1", path: "decks/A.md"}
	key2 := deckKey{vault: "v2", path: "decks/B.md"}
	card1 := ReviewCard{ID: review.CardID{Card: "c1", Template: "T"}}
	card2 := ReviewCard{ID: review.CardID{Card: "c2", Template: "T"}}

	c.put(2, key1, deckCards{reviewCards: []ReviewCard{card1}}, 10)
	if _, ok := c.get(key1); ok {
		t.Fatal("expected put with stale epoch to be ignored")
	}
	c.put(3, key1, deckCards{reviewCards: []ReviewCard{card1, card2}}, 1)
	if _, ok := c.get(key1); ok {
		t.Fatal("expected put with len(reviewCards) > limit to be ignored")
	}
	c.put(3, key1, deckCards{
		deck:        domain.FileStat{Path: "decks/A.md", Size: 10},
		cardModels:  map[string]domain.FileStat{"Term.md": {Path: "Term.md", Size: 5}},
		reviewCards: []ReviewCard{card1},
	}, 1)
	if _, ok := c.get(key1); !ok {
		t.Fatal("expected put with len(reviewCards) == limit to be stored")
	}
	c.put(3, key2, deckCards{
		deck:        domain.FileStat{Path: "decks/B.md", Size: 10},
		cardModels:  map[string]domain.FileStat{"Term.md": {Path: "Term.md", Size: 5}},
		reviewCards: []ReviewCard{card2},
	}, 2)
	c.keep("v1", []string{"decks/A.md"})
	if _, ok := c.get(key2); !ok {
		t.Fatal("expected keep on v1 to leave v2 entry untouched")
	}
	c.invalidate("v1", []string{"Other.md"})
	if c.epoch != 4 {
		t.Fatalf("expected invalidate to increment epoch to 4, got %d", c.epoch)
	}
	if _, ok := c.get(key2); !ok {
		t.Fatal("expected invalidate on v1 to leave v2 entry untouched")
	}
	c.drop(key1)
	if _, ok := c.get(key1); ok || c.order.Len() != 1 {
		t.Fatalf("expected drop(key1) to remove key1 from decks and order list, order.Len()=%d", c.order.Len())
	}
	c.invalidateAll()
	if c.epoch != 5 || c.total != 0 || c.order.Len() != 0 || len(c.decks) != 0 {
		t.Fatalf("unexpected state after invalidateAll: epoch=%d total=%d order=%d decks=%d",
			c.epoch, c.total, c.order.Len(), len(c.decks))
	}

	if got := getEntry(&list.Element{Value: "not-cached"}); got.key != (deckKey{}) || got.deck.Size != 0 {
		t.Fatalf("expected zero cached from non-cached element, got %+v", got)
	}
	if got := getEntry(&list.Element{Value: (*cacheEntry)(nil)}); got.key != (deckKey{}) || got.deck.Size != 0 {
		t.Fatalf("expected zero cached from nil *cached element, got %+v", got)
	}

	// Test isCurrent when len(e.cardModels) != len(cardModels).
	dc := deckCards{
		deck:       domain.FileStat{Path: "decks/A.md", Size: 10},
		cardModels: map[string]domain.FileStat{"M1.md": {Path: "M1.md", Size: 5}},
	}
	if dc.isCurrent(
		domain.FileStat{Path: "decks/A.md", Size: 10},
		map[string]domain.FileStat{
			"M1.md": {Path: "M1.md", Size: 5},
			"M2.md": {Path: "M2.md", Size: 5},
		},
	) {
		t.Fatal("expected isCurrent false when cardModels map has extra entries")
	}

	// Test getCachedCards branches: deck StatFile error drops cache entry, cardModel StatFile error drops cache entry,
	// and !isCurrent drops cache entry.
	statDeckErr := false
	statModelErr := false
	modShift := time.Duration(0)
	readerDynamic := stubVaultReader{
		statFn: func(_ context.Context, path string) (domain.FileStat, error) {
			if path == "decks/A.md" {
				if statDeckErr {
					return domain.FileStat{}, errBoom
				}
				return domain.FileStat{Path: path, Kind: domain.KindNote, Size: 10, ModTime: time.Unix(100, 0).Add(modShift)}, nil
			}
			if statModelErr {
				return domain.FileStat{}, errBoom
			}
			return domain.FileStat{Path: path, Kind: domain.KindNote, Size: 5, ModTime: time.Unix(100, 0)}, nil
		},
	}
	rcDyn := NewListReviewCards(stubVaultReaders{reader: readerDynamic}, nil, cards.NewRead(stubVaultReaders{reader: readerDynamic}, nil))
	seedEntry := deckCards{
		deck:        domain.FileStat{Path: "decks/A.md", Kind: domain.KindNote, Size: 10, ModTime: time.Unix(100, 0)},
		cardModels:  map[string]domain.FileStat{"Term.md": {Path: "Term.md", Kind: domain.KindNote, Size: 5, ModTime: time.Unix(100, 0)}},
		reviewCards: []ReviewCard{card1},
	}

	rcDyn.cache.put(0, key1, seedEntry, 10)
	statDeckErr = true
	if got, ok := rcDyn.getCachedCards(ctx, readerDynamic, v, "decks/A.md"); ok || got != nil {
		t.Fatalf("expected false when deck StatFile errors, got %v, %v", got, ok)
	}
	if _, ok := rcDyn.cache.get(key1); ok {
		t.Fatal("expected cache entry dropped on deck StatFile error")
	}

	statDeckErr = false
	rcDyn.cache.put(0, key1, seedEntry, 10)
	statModelErr = true
	if got, ok := rcDyn.getCachedCards(ctx, readerDynamic, v, "decks/A.md"); ok || got != nil {
		t.Fatalf("expected false when cardModel StatFile errors, got %v, %v", got, ok)
	}
	if _, ok := rcDyn.cache.get(key1); ok {
		t.Fatal("expected cache entry dropped on cardModel StatFile error")
	}

	statModelErr = false
	rcDyn.cache.put(0, key1, seedEntry, 10)
	modShift = time.Second
	if got, ok := rcDyn.getCachedCards(ctx, readerDynamic, v, "decks/A.md"); ok || got != nil {
		t.Fatalf("expected false when deck is modified, got %v, %v", got, ok)
	}
	if _, ok := rcDyn.cache.get(key1); ok {
		t.Fatal("expected cache entry dropped when !isCurrent")
	}

	// Test parseDeck error/not-ok, cardModelMemo.get memoization and invalid card model fields,
	// getDeckCards branches (empty CardID, unresolved CardModelLink, !one.isWhole, empty Front/Back),
	// and getSectionName out-of-bounds section index.
	memo := &cardModelMemo{
		read:       cards.NewRead(stubVaultReaders{openErr: errBoom}, nil),
		cardModels: make(map[string]cardModelRead),
	}
	cmRead := memo.get(ctx, v, "BadModel.md")
	if cmRead.isWhole || cmRead.cardModel.Ref.Size != 0 || cmRead.stat.Size != 0 {
		t.Fatalf("expected zero-sized unwhole cardModelRead on error, got %+v", cmRead)
	}
	if gotNil := rc0.parseDeck(ctx, v, "BadDeck.md", 0, memo); gotNil != nil {
		t.Fatalf("expected nil from parseDeck when read.Deck fails, got %v", gotNil)
	}

	env := vaulttest.New(t, vaulttest.Notes{
		"NotAModel.md": vaulttest.NewPreset("NotAModel", "---\ntype: preset\n---\n"),
		"Model.md": vaulttest.NewCardModel("Model", "---\ntype: card-model\nfields:\n  - Front\n---\n"+
			"\n## EmptyFront\n\n### Front\n\n\n### Back\n\n{{Front}}\n"+
			"\n## EmptyBack\n\n### Front\n\n{{Front}}\n\n### Back\n\n\n"+
			"\n## Valid\n\n### Front\n\n{{Front}}\n\n### Back\n\n{{Front}}\n"),
	})
	memoEnv := &cardModelMemo{
		read:       cards.NewRead(env.Ports.Readers, env.Queries),
		cardModels: make(map[string]cardModelRead),
	}
	notModelRead := memoEnv.get(ctx, env.Vault, "NotAModel.md")
	if notModelRead.isWhole {
		t.Fatal("expected note of type preset to not be a whole card model")
	}
	validModelRead := memoEnv.get(ctx, env.Vault, "Model.md")
	if !validModelRead.isWhole {
		t.Fatal("expected Model.md to be whole")
	}
	// Verify memoized entry in m.cardModels is returned even if readers change.
	memoEnv.read = cards.NewRead(stubVaultReaders{openErr: errBoom}, nil)
	if cachedModel := memoEnv.get(ctx, env.Vault, "Model.md"); !cachedModel.isWhole {
		t.Fatal("expected memoized Model.md returned from m.cardModels")
	}

	deckContents := format.DeckContents{
		Path:    "decks/Mix.md",
		Outcome: note.Ok,
		CardModels: map[string]string{
			"BadLink":   "NotAModel.md",
			"ModelLink": "Model.md",
		},
		Body: format.Deck{
			Sections: []format.Section{{Name: "Sec0"}},
			Cards: []format.Card{
				{CardID: "", CardModelLink: "ModelLink", Values: []format.Value{{Field: "Front", Text: "skip-no-id"}}},
				{CardID: "id1", CardModelLink: "UnresolvedLink", Values: []format.Value{{Field: "Front", Text: "skip-unresolved"}}},
				{CardID: "id2", CardModelLink: "BadLink", Values: []format.Value{{Field: "Front", Text: "skip-not-whole"}}},
				{CardID: "id3", CardModelLink: "ModelLink", Section: 0, Values: []format.Value{{Field: "Front", Text: "kept"}}},
			},
		},
	}
	gotCards, usedModels, isWhole := rc0.getDeckCards(ctx, env.Vault, deckContents, memoEnv)
	if isWhole {
		t.Fatal("expected isWhole=false when one card references NotAModel.md")
	}
	if len(gotCards) != 1 || gotCards[0].ID.Card != "id3" || gotCards[0].ID.Template != "Valid" || len(usedModels) != 1 {
		t.Fatalf("expected only id3/Valid card kept, got %+v", gotCards)
	}

	if gotSec := getSectionName(
		format.Deck{Sections: []format.Section{{Name: "Only"}}},
		format.Card{Section: 1},
	); gotSec != "" {
		t.Fatalf("expected empty section name when c.Section == len(d.Sections), got %q", gotSec)
	}
	if gotSec := getSectionName(
		format.Deck{Sections: []format.Section{{Name: "Only"}}},
		format.Card{Section: 0},
	); gotSec != "Only" {
		t.Fatalf("expected Only when c.Section == 0, got %q", gotSec)
	}
}
