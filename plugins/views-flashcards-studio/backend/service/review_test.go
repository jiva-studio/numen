package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func getDeck() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n"+
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"),
		"decks/Words.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n"),
	}
}

func getOtherVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Bird.md": vaulttest.NewCardModel("Bird", "---\ntype: card-model\nfields:\n  - Call\n  - Who\n---\n"+
			"\n## Whose call\n\n### Front\n\n{{Call}}\n\n### Back\n\n{{Who}}\n"),
		"decks/Calls.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Yaffle ^zpqrstvwxy\n\n[[Bird]]\n\n### Call\n\nA laugh across the field\n" +
			"\n### Who\n\nGreen woodpecker\n"),
	}
}

// API is the review as these tests ask it.
type API = reviewHandler

func newAPI(tb testing.TB, notes ...vaulttest.Notes) (*API, []domain.Vault) {
	tb.Helper()
	handler, target, _ := newAPIOn(tb, notes...)
	return handler, target
}

func newAPIOn(tb testing.TB, notes ...vaulttest.Notes) (*API, []domain.Vault, vaulttest.Installation) {
	tb.Helper()
	installation := vaulttest.NewInstallation()
	target := make([]domain.Vault, 0, len(notes))
	for _, one := range notes {
		target = append(target, installation.Add(tb, one))
	}
	backend := New(Config{GetVault: vaulttest.NewVaults(installation.Host), Store: vaulttest.NewFolders(installation.Host), Now: vaulttest.NewClock()})
	if backend.getFlashConfig().Day != (review.Day{Starts: 0, In: time.Local}) {
		tb.Fatalf("unexpected default day: %+v", backend.getFlashConfig().Day)
	}
	return backend.newReviewHandler(), target, installation
}

func newFlashcardsClient(_ *testing.T, handler *API) reviewClient {
	return reviewClient{reviewHandler: handler}
}

func front(t *testing.T, handler *API) *api.WatchCardsDueResponse {
	t.Helper()
	client := newFlashcardsClient(t, handler)

	var out *api.WatchCardsDueResponse
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		out = readCardsDue(t, client)
		if !slices.ContainsFunc(out.Vaults, func(one *api.VaultCardsDue) bool { return one.IsIndexing }) {
			return out
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	t.Fatal("a vault was still being read")
	return out
}

func readCardsDue(
	t *testing.T, client reviewClient,
) *api.WatchCardsDueResponse {
	t.Helper()
	stream, err := client.WatchCardsDue(t.Context(), &api.WatchCardsDueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	out, pos, first := &api.WatchCardsDueResponse{}, map[string]int{}, true
	for stream.Receive() {
		response := stream.Msg()
		if first {
			first = false
			out.Day, out.Vaults = response.Day, response.Vaults
			for where, one := range out.Vaults {
				pos[one.ID] = where
			}
			continue
		}
		one := response.Counted
		if one == nil {
			// A repeated list, which the stream emits while a count is still running so
			// that a closed page is detected.
			continue
		}
		where, items := pos[one.ID]
		if !items {
			t.Fatalf("unexpected vault %s in count response", one.ID)
		}
		out.Vaults[where] = one
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func startSession(t *testing.T, handler *API, v domain.Vault) *api.StartSessionResponse {
	t.Helper()
	out, err := handler.StartSession(t.Context(),
		&api.StartSessionRequest{Vault: string(v.ID)})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func getRunFiles(t *testing.T, store ports.HostFolder) []string {
	t.Helper()
	entries, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

// A vault is answered on its own. Work done in one vault does not count toward
// another: the two vaults share no card id, no review card and no word, so nothing
// can pass between them by similarity.
func TestAnAnswerInOneVaultPreservesTheOtherVaultDueCards(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck(), getOtherVault())
	one, two := target[0], target[1]

	was := findVaultCount(t, front(t, handler), string(two.ID))

	session := startSession(t, handler, one)
	for _, card := range session.Cards {
		if _, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
			Vault: string(one.ID), Run: session.Run,
			CardID: card.CardID, Template: card.Template,
			Rating: api.RatingEasy,
		}); err != nil {
			t.Fatal(err)
		}
	}

	after := front(t, handler)
	if now := findVaultCount(t, after, string(two.ID)); now.New != was.New ||
		now.Due != was.Due || now.ReviewCards != was.ReviewCards {
		t.Errorf("the other vault came to %+v, having come to %+v", now, was)
	}
	if now := findVaultCount(t, after, string(one.ID)); now.New != 0 || now.Due != 0 {
		t.Errorf("the answered vault still dueTotal %+v", now)
	}
	// Nothing was written into the other vault's folder either.
	if names := getRunFiles(t, installation.GetVault(two.ID).Store); len(names) != 0 {
		t.Errorf("the other vault holds %v", names)
	}
}

func findVaultCount(t *testing.T, resp *api.WatchCardsDueResponse, id string) *api.VaultCardsDue {
	t.Helper()
	for _, one := range resp.Vaults {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("vault %s not found in response", id)
	return nil
}

// An answer is written to the run's own file, and the identifier it is returned
// with is what taking it back names.
func TestAnAnswerIsSavedAndCanBeTakenBack(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck())
	v := target[0]

	session := startSession(t, handler, v)
	card := session.Cards[0]

	provided, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault:      string(v.ID),
		Run:        session.Run,
		CardID:     card.CardID,
		Template:   card.Template,
		Rating:     api.RatingGood,
		DurationMs: 1200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if provided.Answer == "" {
		t.Fatal("the answer came back with nothing to take it back by")
	}

	if undone, err := handler.UndoReview(t.Context(), &api.UndoReviewRequest{
		Vault:  string(v.ID),
		Run:    session.Run,
		Answer: provided.Answer,
	}); err != nil || undone == nil {
		t.Fatalf("the undo returned %v and %v", undone, err)
	}

	store := installation.GetVault(v.ID).Store
	names := getRunFiles(t, store)
	if len(names) != 1 {
		t.Fatalf("a session writes one file, the vault holds %v", names)
	}
	log, err := store.Read(t.Context(), names[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), `"ms":1200`) {
		t.Errorf("the log is %q, want the 1200 ms of the answer", log)
	}
}

// A session opened on a vault the index does not carry fails with an error.
func TestSessionDownToAVaultTheIndexDoesNotCarryIsRefused(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck())
	installation.GetVault(target[0].ID).SetIndexState(host.IndexState{Status: host.Indexing})

	_, err := handler.StartSession(t.Context(),
		&api.StartSessionRequest{Vault: string(target[0].ID)})
	if codeOf(err) != server.CodeFailedPrecondition {
		t.Fatalf("failed with %v: %v", codeOf(err), err)
	}
	if !hasCause(err, flashcards.ErrNotCarried) {
		t.Errorf("says %q, and not that the index does not carry the vault", err)
	}
}

// TestWatchCardsDue_CountsEveryVault verifies all vaults are reported.
func TestWatchCardsDue_CountsEveryVault(t *testing.T) {
	handler, target := newAPI(t, getDeck(), getOtherVault())

	out := front(t, handler)
	if len(out.Vaults) != len(target) {
		t.Fatalf("counted %d of %d vaults", len(out.Vaults), len(target))
	}
	for _, one := range out.Vaults {
		if one.ReviewCards != 1 || one.New != 1 {
			t.Errorf("got %s = %+v, want Review cards=1, New=1", one.Name, one)
		}
	}
}
