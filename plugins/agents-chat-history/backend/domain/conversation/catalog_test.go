package conversation

import (
	"testing"
	"time"
)

func TestBuildChatOrdersTurnsByTimeAndRun(t *testing.T) {
	start := time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC)
	turns := []Turn{
		{ChatID: "chat", Reference: Reference{RunID: "c"}, Question: "last", WrittenAt: start.Add(2 * time.Minute)},
		{ChatID: "chat", Reference: Reference{RunID: "b"}, Question: "tie second", WrittenAt: start.Add(time.Minute)},
		{ChatID: "chat", Reference: Reference{RunID: "a"}, Question: "tie first", WrittenAt: start.Add(time.Minute)},
		{ChatID: "chat", Reference: Reference{RunID: "d"}, Question: "first", WrittenAt: start},
	}
	chat := BuildChat(turns, Name{})
	want := []Reference{{RunID: "d"}, {RunID: "a"}, {RunID: "b"}, {RunID: "c"}}
	if len(chat.Turns) != len(want) {
		t.Fatalf("got %d turns, want %d", len(chat.Turns), len(want))
	}
	for i := range want {
		if chat.Turns[i].RunID != want[i].RunID {
			t.Fatalf("turn %d is %q, want %q", i, chat.Turns[i].RunID, want[i].RunID)
		}
	}
}

func TestAddTurnKeepsTheLatestModificationDate(t *testing.T) {
	start := time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC)
	turn := Turn{
		ChatID:     "chat",
		Reference:  Reference{RunID: "run"},
		Question:   "Hello",
		WrittenAt:  start,
		ModifiedAt: start.Add(5 * time.Minute),
	}
	chat := (Chat{}).AddTurn(turn)
	if !chat.Summary.LastModifiedAt.Equal(turn.ModifiedAt) {
		t.Fatalf("LastModifiedAt is %v, want %v", chat.Summary.LastModifiedAt, turn.ModifiedAt)
	}
}

func TestFindTurnReturnsThePositionOrMinusOne(t *testing.T) {
	chat := Chat{Turns: []Reference{{RunID: "a"}, {RunID: "b"}}}
	for _, test := range []struct {
		name  string
		runID string
		want  int
	}{
		{"first turn", "a", 0},
		{"second turn", "b", 1},
		{"missing turn", "c", -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := chat.FindTurn(test.runID); got != test.want {
				t.Errorf("FindTurn(%q) = %d, want %d", test.runID, got, test.want)
			}
		})
	}
}

func TestIsSameComparesEverySummaryFieldAndTurns(t *testing.T) {
	start := time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC)
	base := Chat{
		Summary: Summary{
			Revision:       1,
			ChatID:         "chat",
			Title:          "one",
			CreatedAt:      start,
			LastMessageAt:  start.Add(time.Minute),
			LastModifiedAt: start.Add(2 * time.Minute),
		},
		Turns: []Reference{{RunID: "run"}},
	}
	same := base
	same.Summary.Revision = 2
	same.Turns = append([]Reference(nil), base.Turns...)
	if !base.IsSame(same) {
		t.Fatal("chats with the same fields at different revisions compare unequal")
	}
	for _, test := range []struct {
		name   string
		change func(*Chat)
	}{
		{"turns", func(chat *Chat) { chat.Turns = []Reference{{RunID: "other"}} }},
		{"title", func(chat *Chat) { chat.Summary.Title = "two" }},
		{"creation date", func(chat *Chat) { chat.Summary.CreatedAt = start.Add(time.Second) }},
		{"last message date", func(chat *Chat) { chat.Summary.LastMessageAt = start.Add(2 * time.Minute) }},
		{"last modification date", func(chat *Chat) { chat.Summary.LastModifiedAt = start.Add(3 * time.Minute) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := base
			other.Turns = append([]Reference(nil), base.Turns...)
			test.change(&other)
			if base.IsSame(other) {
				t.Errorf("chats with a different %s compare equal", test.name)
			}
		})
	}
}

func TestHasTurnsOfChecksForMissingTurns(t *testing.T) {
	all := Chat{Turns: []Reference{{RunID: "a"}, {RunID: "b"}}}
	if !all.HasTurnsOf(Chat{Turns: []Reference{{RunID: "a"}}}) {
		t.Fatal("removed a subset of the turns it has")
	}
	if all.HasTurnsOf(Chat{Turns: []Reference{{RunID: "a"}, {RunID: "c"}}}) {
		t.Fatal("kept a chat with a turn it does not have")
	}
}

func TestRemoveChatClearsItsWait(t *testing.T) {
	start := time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC)
	catalog := Catalog{
		Revision: 3,
		Chats:    map[string]Chat{"chat": {Summary: Summary{ChatID: "chat"}}},
		Deleted:  map[string]bool{},
		Waits: map[string]Wait{
			"chat":  {FoundAt: start, SeenAt: start},
			"other": {FoundAt: start, SeenAt: start},
		},
	}
	catalog.RemoveChat("chat")
	if _, exists := catalog.Waits["chat"]; exists {
		t.Fatal("kept the wait of the removed chat")
	}
	if _, exists := catalog.Waits["other"]; !exists {
		t.Fatal("removed the wait of another chat")
	}
	if _, exists := catalog.Chats["chat"]; exists {
		t.Fatal("kept the removed chat")
	}
	if !catalog.Deleted["chat"] {
		t.Fatal("did not mark the removed chat as deleted")
	}
	if catalog.Revision != 4 {
		t.Fatalf("revision is %d, want 4", catalog.Revision)
	}
}
