package service

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

func getDeck() map[string]string {
	return map[string]string{
		"Term.md": "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n" +
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n",
		"decks/Words.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n",
	}
}

func getOtherVault() map[string]string {
	return map[string]string{
		"Bird.md": "---\ntype: card-model\nfields:\n  - Call\n  - Who\n---\n" +
			"\n## Whose call\n\n### Front\n\n{{Call}}\n\n### Back\n\n{{Who}}\n",
		"decks/Calls.md": "---\ntype: deck\n---\n" +
			"\n## Yaffle ^zpqrstvwxy\n\n[[Bird]]\n\n### Call\n\nA laugh across the field\n" +
			"\n### Who\n\nGreen woodpecker\n",
	}
}

// API is the review as these tests ask it.
type API = reviewHandler

func newAPI(tb testing.TB, notes ...map[string]string) (*API, []domain.Vault) {
	tb.Helper()
	handler, target, _ := newAPIOn(tb, notes...)
	return handler, target
}

func newAPIOn(tb testing.TB, notes ...map[string]string) (*API, []domain.Vault, vaulttest.Installation) {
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

// A run belongs to the vault it was opened on, and an answer naming another
// vault's run fails.
func TestRecordReview_ErrorsOnRunOfOtherVault(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck(), getOtherVault())
	one, two := target[0], target[1]

	session := startSession(t, handler, one)
	if len(session.Cards) == 0 {
		t.Fatal("the vault dueTotal nothing to answer")
	}
	card := session.Cards[0]

	_, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault:    string(two.ID),
		Run:      session.Run,
		CardID:   card.CardID,
		Template: card.Template,
		Rating:   api.RatingGood,
	})
	if err == nil {
		t.Fatal("an answer named against another vault's run was written")
	}
	if codeOf(err) != server.CodeNotFound {
		t.Errorf("failed with %v", codeOf(err))
	}

	// And nothing of it reached the other vault's folder.
	if targetVal := getRunFiles(t, installation.Host.Store().With(two.ID)); len(targetVal) != 0 {
		t.Errorf("the vault holds %v", targetVal)
	}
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

// A session that is over is over: the run it wrote is never appended to again,
// so a page holding its name from an hour ago writes nothing.
func TestARunIsClosedByTheNextSessionOnItsVault(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	v := target[0]

	was := startSession(t, handler, v)
	now := startSession(t, handler, v)
	if was.Run == now.Run {
		t.Fatal("a second session wrote to the file the first opened")
	}

	card := now.Cards[0]
	_, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault:    string(v.ID),
		Run:      was.Run,
		CardID:   card.CardID,
		Template: card.Template,
		Rating:   api.RatingGood,
	})
	if codeOf(err) != server.CodeNotFound {
		t.Fatalf("the session was over and the answer failed with %v", codeOf(err))
	}
	if !hasCause(err, flashcards.ErrNoRun) {
		t.Errorf("failed with %v", err)
	}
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
	if names := getRunFiles(t, installation.Host.Store().With(two.ID)); len(names) != 0 {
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

	if _, err := handler.UndoReview(t.Context(), &api.UndoReviewRequest{
		Vault:  string(v.ID),
		Run:    session.Run,
		Answer: provided.Answer,
	}); err != nil {
		t.Fatal(err)
	}

	if names := getRunFiles(t, installation.Host.Store().With(v.ID)); len(names) != 1 {
		t.Errorf("a session writes one file, the vault holds %v", names)
	}
}

// An answer outside the four is the caller's mistake and fails as one.
func TestAnAnswerOutsideTheFourIsRefused(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	v := target[0]
	session := startSession(t, handler, v)
	card := session.Cards[0]

	_, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault: string(v.ID), Run: session.Run,
		CardID: card.CardID, Template: card.Template,
		Rating: api.RatingUnspecified,
	})
	if codeOf(err) != server.CodeInvalidArgument {
		t.Errorf("failed with %v", codeOf(err))
	}
}

// Every vault the review counts is in the index before it is counted: a vault being read into the
// index has nothing to show, and its numbers arrive with the count that follows.
func TestAVaultIsIndexedBeforeItIsCounted(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck(), getDeck())
	installation.GetVault(target[1].ID).SetIndexState(host.IndexState{Status: host.Indexing})

	// A vault whose index walk is incomplete has no count, and its row reports that.
	rows := map[string]*api.VaultCardsDue{}
	for _, one := range readCardsDue(t, newFlashcardsClient(t, handler)).Vaults {
		rows[one.ID] = one
	}
	if got := rows[string(target[1].ID)]; !got.IsIndexing || got.Unread != "" {
		t.Errorf("a vault being read came back %+v", got)
	}
	if got := rows[string(target[0].ID)]; got.IsIndexing || got.New == 0 {
		t.Errorf("a vault the index carries came back %+v", got)
	}

	// The reading finishes and the count that follows it holds the cards.
	installation.GetVault(target[1].ID).SetIndexState(host.IndexState{Status: host.Indexed})
	for _, one := range front(t, handler).Vaults {
		if one.Unread != "" || one.New == 0 {
			t.Errorf("a vault came back %+v", one)
		}
	}
}

// A vault the index could not read is uncounted, and the row reports why.
func TestAVaultTheIndexCouldNotReadIsUncountedAndReturnsWhy(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck())
	installation.GetVault(target[0].ID).SetIndexState(host.IndexState{Status: host.IndexFailed, Reason: "the disk is full"})

	one := front(t, handler).Vaults[0]

	if one.IsIndexing || one.Unread != "the disk is full" {
		t.Errorf("a vault nothing could read came back %+v", one)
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

// A question about a vault the installation does not hold fails.
func TestAQuestionAboutAVaultThatNoVaultContainsIsRefused(t *testing.T) {
	handler, _ := newAPI(t)
	_, err := handler.StartSession(t.Context(),
		&api.StartSessionRequest{Vault: "nothing"})
	if codeOf(err) != server.CodeNotFound {
		t.Errorf("failed with %v", codeOf(err))
	}
	if !hasCause(err, host.ErrUnknownVault) {
		t.Errorf("failed with %v", err)
	}
}

// What each of the four would do to the card is worked out with the card, so a
// person choosing between them is shown what they are choosing between.
func TestStartSession_CardsCarryRatingIntervals(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	session := startSession(t, handler, target[0])
	ahead := session.Cards[0].Intervals

	if ahead == nil {
		t.Fatal("the card was asked without saying where the four would leave it")
	}
	if !(ahead.Again < ahead.Hard &&
		ahead.Hard < ahead.Good &&
		ahead.Good < ahead.Easy) {
		t.Errorf("the four come round at %+v", ahead)
	}
}

// A deck that could not be assigned card ids is reported to the user, so the
// missing cards are identifiable.
func TestASessionReturnsWhichDecksItCouldNotMark(t *testing.T) {
	handler, target, installation := newAPIOn(t, map[string]string{
		"Term.md": getDeck()["Term.md"],
		// The card carries no card id, so the deck is written to give it one.
		"decks/Own.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nLeaves\n",
	})
	v := target[0]

	// A deck nothing may write is a deck that keeps its cards out of the
	// session, and it is named.
	installation.GetVault(v.ID).RefuseWriting("decks/Own.md", fs.ErrPermission)

	session := startSession(t, handler, v)
	if len(session.Unwritten) != 1 || session.Unwritten[0] != "decks/Own.md" {
		t.Errorf("the session says %v could not be marked", session.Unwritten)
	}
	if len(session.Cards) != 0 {
		t.Errorf("a card with no card id was asked: %+v", session.Cards)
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

func TestWatchCardsDue_DoesNotModifyVaultFiles(t *testing.T) {
	handwritten := map[string]string{
		"Term.md": getDeck()["Term.md"],
		"decks/Own.md": "---\ntype: deck\n---\n" +
			"\n## Leaf mold\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nLeaves\n",
	}
	handler, target := newAPI(t, handwritten)
	pos := filepath.Join(target[0].Path, "decks", "Own.md")

	before, err := os.ReadFile(pos)
	if err != nil {
		t.Fatal(err)
	}
	front(t, handler)
	after, err := os.ReadFile(pos)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("the deck was written\n was %q\n now %q", before, after)
	}
}
