package plugins

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const (
	chatHistoryPlugin  = "agents-chat-history"
	chatHistoryService = "md.numen.agents.chat.history/"
	relevanceService   = "md.numen.tools.search.relevance/"
	bedsChat           = "00000000-0000-4000-8000-000000000001"
	seedsChat          = "00000000-0000-4000-8000-000000000002"
	manualFloor        = 0.7
)

func TestSyncSendsTheDataOfThePlugins(t *testing.T) {
	// The importer asks this proxy for the title of the video, and gets none.
	servePageThroughProxy(t, "http://compost.garden.test/winter", compostPage)
	addFailingPrograms(t, "yt-dlp", "ffmpeg")
	first, second := startTwoSyncedComputers(t, map[string]string{
		"Term.md": termModel, "Plants.md": "---\ntype: deck\n---\n" + seedCard,
	}, chatHistoryPlugin, flashcardsPlugin, relevancePlugin, importerPlugin, embeddingsPlugin, llmConnectionsPlugin)
	server := startEmbeddingServer(t)
	first.connectEmbeddings(t, server)
	second.connectEmbeddings(t, server)

	first.askAgent(t, bedsChat, "Which bed gets the beans?")
	second.askAgent(t, seedsChat, "Which seeds are left?")
	first.answerCard(t, "Plants.md")
	first.setSearchFloor(t, true, manualFloor)
	sixMonths := chatPeriod{Unit: "months", Count: 6}
	first.setChatPeriod(t, sixMonths)
	page := first.createVideoLink(t)

	for _, c := range []*core{first, second} {
		c.waitForChats(t, "Which bed gets the beans?", "Which seeds are left?")
	}
	second.waitForReviews(t, 1)
	second.waitForSearchFloor(t, "the manual floor", func(floor searchFloor) bool {
		return floor.Source == "manual" && floor.Floor == manualFloor
	})
	second.waitForChatPeriod(t, sixMonths)
	second.waitForNote(t, page, readNote(t, first, page))

	deleted := map[string]string{"vaultId": second.getVaultState(t).ID, "chatId": bedsChat}
	if err := second.call(t.Context(), chatHistoryService+"DeleteChat", deleted, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	second.setSearchFloor(t, false, 0)
	forever := chatPeriod{Unit: "forever", Count: 0}
	second.setChatPeriod(t, forever)

	for _, c := range []*core{first, second} {
		c.waitForChats(t, "Which seeds are left?")
	}
	first.waitForChatPeriod(t, forever)
	first.waitForSearchFloor(t, "the automatic floor", func(floor searchFloor) bool { return floor.Source != "manual" })
}

func addFailingPrograms(t *testing.T, names ...string) {
	t.Helper()
	// A plugin starts when the programs it needs are on the machine, and the core of a test downloads none.
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func (c *core) askAgent(t *testing.T, chat, question string) {
	t.Helper()
	vault, run := c.getVaultState(t).ID, chat[:len(chat)-2]+"1"+chat[len(chat)-1:]
	begun := map[string]string{
		"vaultId": vault, "chatId": chat, "runId": run, "questionId": chat[:len(chat)-2] + "2" + chat[len(chat)-1:],
		"answerId": chat[:len(chat)-2] + "3" + chat[len(chat)-1:], "parentId": "", "text": question, "agent": "numen", "model": "local",
	}
	if err := c.call(t.Context(), chatHistoryService+"BeginTurn", begun, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	finished := map[string]any{
		"vaultId": vault, "chatId": chat, "runId": run, "sequence": 1, "text": "The one along the southern wall.",
		"status": "completed", "error": "", "agent": "numen", "model": "local",
	}
	if err := c.call(t.Context(), chatHistoryService+"FinishTurn", finished, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) waitForChats(t *testing.T, want ...string) {
	t.Helper()
	vault := c.getVaultState(t).ID
	waitFor(t, fmt.Sprintf("the chats %q", want), func(ctx context.Context) error {
		var list struct {
			Chats []struct {
				Title string `json:"title"`
			} `json:"chats"`
		}
		request := map[string]any{"vaultId": vault, "sort": "lastMessageAt", "order": "desc", "limit": 20, "cursor": ""}
		if err := c.call(ctx, chatHistoryService+"ListChats", request, &list); err != nil {
			return err
		}
		var titles []string
		for _, chat := range list.Chats {
			titles = append(titles, chat.Title)
		}
		slices.Sort(titles)
		if !slices.Equal(titles, want) {
			return fmt.Errorf("the chats are %q", titles)
		}
		return nil
	})
}

type chatPeriod struct {
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

func (c *core) setChatPeriod(t *testing.T, period chatPeriod) {
	t.Helper()
	var preview struct {
		Token string `json:"token"`
	}
	if err := c.call(t.Context(), chatHistoryService+"PreviewRetention", period, &preview); err != nil {
		t.Fatal(err)
	}
	if err := c.call(t.Context(), chatHistoryService+"ConfirmRetention", preview, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) waitForChatPeriod(t *testing.T, want chatPeriod) {
	t.Helper()
	waitFor(t, "the period the chats are kept for", func(ctx context.Context) error {
		var period chatPeriod
		if err := c.call(ctx, chatHistoryService+"GetRetention", struct{}{}, &period); err != nil {
			return err
		}
		if period != want {
			return fmt.Errorf("the period is %+v", period)
		}
		return nil
	})
}

func (c *core) answerCard(t *testing.T, deck string) {
	t.Helper()
	session := c.startSession(t, deck)
	if len(session.Cards) != 1 {
		t.Fatalf("the session has %d cards, want the one of the deck", len(session.Cards))
	}
	review := map[string]any{
		"vault": c.getVaultState(t).ID, "run": session.Run, "rating": "good",
		"cardId": session.Cards[0].CardID, "template": session.Cards[0].Template,
	}
	if err := c.call(t.Context(), flashcardsService+"RecordReview", review, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) waitForReviews(t *testing.T, want int) {
	t.Helper()
	vault := c.getVaultState(t).ID
	waitFor(t, "the review of the other computer", func(ctx context.Context) error {
		var days struct {
			Reviewed int `json:"reviewed"`
		}
		if err := c.call(ctx, flashcardsService+"ListReviewDays", map[string]any{"vault": vault}, &days); err != nil {
			return err
		}
		if days.Reviewed != want {
			return fmt.Errorf("%d reviews are counted", days.Reviewed)
		}
		return nil
	})
}

func (c *core) setSearchFloor(t *testing.T, isManual bool, floor float64) {
	t.Helper()
	choice := map[string]any{"isManual": isManual, "floor": floor}
	// The plugin refuses a floor until the core has connected the embedding model.
	waitFor(t, "the choice of the floor", func(ctx context.Context) error {
		return c.call(ctx, relevanceService+"SetFloor", choice, &struct{}{})
	})
}

func (c *core) waitForSearchFloor(t *testing.T, subject string, isWanted func(searchFloor) bool) {
	t.Helper()
	waitFor(t, subject, func(ctx context.Context) error {
		floor, err := c.getSearchFloor(ctx)
		if err != nil {
			return err
		}
		if !isWanted(floor) {
			return fmt.Errorf("the floor is %+v", floor)
		}
		return nil
	})
}

func (c *core) createVideoLink(t *testing.T) string {
	t.Helper()
	var created struct {
		Paths []string `json:"paths"`
	}
	links := map[string]any{"folder": "", "urls": []string{"https://www.youtube.com/watch?v=tidalmill01"}}
	if err := c.call(t.Context(), "md.numen.tools.media.importer/CreateLinks", links, &created); err != nil || len(created.Paths) != 1 {
		t.Fatalf("the link note was not created: %+v, %v", created, err)
	}
	pages, err := filepath.Glob(filepath.Join(c.vault, ".numen/md.numen.tools.media.importer/*.html"))
	if err != nil || len(pages) != 1 {
		t.Fatalf("the player pages are %q, %v", pages, err)
	}
	if info, err := os.Stat(pages[0]); err != nil || info.Size() == 0 {
		t.Fatalf("the player page is empty: %v", err)
	}
	page, err := filepath.Rel(c.vault, pages[0])
	if err != nil {
		t.Fatal(err)
	}
	return page
}
