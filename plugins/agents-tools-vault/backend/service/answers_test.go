package service_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
)

const (
	guidePath = "library/Bird Guide.pdf"
	guideText = domain.TextVersionID("org.example.reader/page-text")
	chatID    = "00000000-0000-4000-8000-000000000001"
	messageID = "00000000-0000-4000-8000-000000000002"
)

// toolCase is one call of a tool: what the host has, the arguments, the whole answer, and what the call sent to the
// host. HASH in the arguments is the hash of the note at path before the call, and in the answer after it.
type toolCase struct {
	name      string
	tool      string
	setup     func(toolHost)
	arguments string
	context   map[string]string
	answer    string
	path      string
	content   string
	calls     []testsupport.Call
}

func getToolCases() []toolCase {
	cases := getNoteCases()
	cases = append(cases, getArrangeCases()...)
	cases = append(cases, getLinkCases()...)
	cases = append(cases, getVaultCases()...)
	return append(cases, getLibraryCases()...)
}

func getNoteCases() []toolCase {
	return []toolCase{{
		name: "note_read returns a part of the prose", tool: "note_read",
		arguments: `{"path":"Rocks/Basalt.md","offset":9,"length":16}`, path: "Rocks/Basalt.md", content: basalt,
		answer: `{"path":"Rocks/Basalt.md","title":"Flood Basalt","text":"A volcanic rock.","offset":9,"total":48,
			"nextOffset":25,"fingerprint":"HASH"}`,
	}, {
		name: "note_read leaves out the next offset of a whole note", tool: "note_read",
		arguments: `{"path":"Minerals"}`, path: "Minerals.md", content: minerals,
		answer: `{"path":"Minerals.md","title":"Minerals","text":"Quartz and feldspar.\n","offset":0,"total":21,"fingerprint":"HASH"}`,
	}, {
		name: "note_write writes over the version of the fingerprint", tool: "note_write",
		arguments: `{"path":"Rocks/Granite.md","text":"Coarse grains.\n","fingerprint":"HASH"}`,
		path:      "Rocks/Granite.md", content: "---\ntitle: Granite\n---\nCoarse grains.\n",
		answer: `{"path":"Rocks/Granite.md","fingerprint":"HASH","bytes":38}`,
	}, {
		name: "note_edit replaces the passage", tool: "note_edit",
		arguments: `{"path":"Minerals.md","oldText":"feldspar","newText":"mica"}`, path: "Minerals.md", content: "Quartz and mica.\n",
		answer: `{"path":"Minerals.md","fingerprint":"HASH","bytes":17}`,
	}, {
		name: "note_create creates the note in the folder", tool: "note_create",
		arguments: `{"title":"Pumice","folder":"Rocks","text":"It floats."}`, path: "Rocks/Pumice.md", content: "It floats.\n",
		answer: `{"path":"Rocks/Pumice.md","fingerprint":"HASH","bytes":11}`,
	}, {
		name: "note_create connects the note and moves it to the folder", tool: "note_create",
		setup: func(h toolHost) {
			h.arranger.RelatedPath = "Rocks/Obsidian.md"
			h.arranger.Moves = []host.NoteMove{{Move: domain.MoveResult{From: "Rocks/Obsidian.md", To: "Archive/Obsidian.md", IsMoved: true}}}
		},
		arguments: `{"title":"Obsidian","folder":"Archive","text":"Glass.","related":"Rocks/Basalt.md","role":"child"}`,
		path:      "Archive/Obsidian.md", content: obsidian + "Glass.\n",
		answer: `{"path":"Archive/Obsidian.md","fingerprint":"HASH","bytes":54}`,
		calls: []testsupport.Call{
			{"CreateRelatedNote", "Rocks/Basalt.md", domain.RoleChild, "Obsidian"},
			{"MoveNotes", []string{"Rocks/Obsidian.md"}, "Archive"},
		},
	}, {
		name: "note_heading_list counts the lines from one", tool: "note_heading_list",
		arguments: `{"path":"Rocks/Basalt.md"}`,
		answer: `{"path":"Rocks/Basalt.md","headings":[
			{"level":1,"text":"Basalt","line":1,"start":0},{"level":2,"text":"Origin","line":3,"start":26}]}`,
	}, {
		name: "note_search returns the best match and the number of matches", tool: "note_search",
		arguments: `{"query":"rock","limit":1}`,
		answer: `{"query":"rock","total":2,"matches":[
			{"path":"Rocks/Basalt.md","title":"Flood Basalt","snippet":"A volcanic rock.","line":2,"score":115}]}`,
	}, {
		name: "note_list returns a page of the folder", tool: "note_list",
		arguments: `{"folder":"Rocks","limit":1}`,
		answer:    `{"notes":[{"path":"Rocks/Basalt.md","title":"Flood Basalt"}],"total":2,"nextOffset":1}`,
	}, {
		name: "note_list leaves out the next offset of the last page", tool: "note_list",
		arguments: `{"folder":"Rocks","limit":1,"offset":1}`,
		answer:    `{"notes":[{"path":"Rocks/Granite.md","title":"Granite"}],"total":2}`,
	}, {
		name: "note_title_list leaves out the identifier a note does not have", tool: "note_title_list",
		arguments: `{"paths":["Rocks/Basalt.md","Minerals.md","Rocks/Pumice.md"]}`,
		answer: `{"notes":[{"path":"Rocks/Basalt.md","title":"Flood Basalt","id":"01H7X1234567890ABCDEFGHJKM"},
			{"path":"Minerals.md","title":"Minerals"}],"missingPaths":["Rocks/Pumice.md"]}`,
	}, {
		name: "note_resolve returns the paths of the name", tool: "note_resolve",
		arguments: `{"name":"Granite"}`, answer: `{"paths":["Rocks/Granite.md"]}`,
	}}
}

func getArrangeCases() []toolCase {
	return []toolCase{{
		name: "note_rename returns the move of the file", tool: "note_rename",
		setup: func(h toolHost) {
			h.arranger.Rename = host.NoteRename{Path: "Rocks/Lava.md", Title: "Lava", Move: &domain.MoveResult{
				From: "Rocks/Basalt.md", To: "Rocks/Lava.md", IsMoved: true, Repaired: []string{"Minerals.md"},
			}}
		},
		arguments: `{"path":"Rocks/Basalt.md","title":"Lava"}`,
		answer: `{"path":"Rocks/Lava.md","title":"Lava","nameSource":"frontmatter",
			"move":{"from":"Rocks/Basalt.md","path":"Rocks/Lava.md","repairedNotes":["Minerals.md"],"brokenLinks":[]}}`,
		calls: []testsupport.Call{{"RenameNote", "Rocks/Basalt.md", "Lava"}},
	}, {
		name: "note_rename of a note without a title key names the file as the source", tool: "note_rename",
		setup: func(h toolHost) {
			h.arranger.Rename = host.NoteRename{Path: "Ores.md", Title: "Ores", IsFilenamed: true}
		},
		arguments: `{"path":"Minerals.md","title":"Ores"}`,
		answer:    `{"path":"Ores.md","title":"Ores","nameSource":"filename"}`,
		calls:     []testsupport.Call{{"RenameNote", "Minerals.md", "Ores"}},
	}, {
		name: "note_move returns the notes moved before the call was canceled", tool: "note_move",
		setup: func(h toolHost) {
			h.arranger.Moves = []host.NoteMove{
				{Move: domain.MoveResult{
					From: "Rocks/Basalt.md", To: "Archive/Basalt.md", IsMoved: true, Repaired: []string{"Minerals.md"}, Dangling: []string{"Beds.md"},
				}},
				{Move: domain.MoveResult{From: "Rocks/Granite.md"}, Err: host.ErrNotAttempted},
			}
		},
		arguments: `{"paths":["Rocks/Basalt.md","Rocks/Granite.md"],"folder":"Archive"}`,
		answer: `{"results":[
			{"from":"Rocks/Basalt.md","path":"Archive/Basalt.md","repairedNotes":["Minerals.md"],"brokenLinks":["Beds.md"]},
			{"from":"Rocks/Granite.md","error":"the call was canceled before this note was changed"}]}`,
		calls: []testsupport.Call{{"MoveNotes", []string{"Rocks/Basalt.md", "Rocks/Granite.md"}, "Archive"}},
	}, {
		name: "note_remove returns the notes removed before the call was canceled", tool: "note_remove",
		setup: func(h toolHost) {
			h.arranger.Removals = []host.NoteRemoval{
				{Path: "Rocks/Basalt.md", TrashPath: ".trash/Basalt.md", BrokenLinks: []string{"Minerals.md"}},
				{Path: "Rocks/Granite.md", Err: host.ErrNotAttempted},
			}
		},
		arguments: `{"paths":["Rocks/Basalt.md","Rocks/Granite.md"]}`,
		answer: `{"results":[{"path":"Rocks/Basalt.md","trashPath":".trash/Basalt.md","brokenLinks":["Minerals.md"]},
			{"path":"Rocks/Granite.md","error":"the call was canceled before this note was changed"}]}`,
		calls: []testsupport.Call{{"RemoveNotes", []string{"Rocks/Basalt.md", "Rocks/Granite.md"}}},
	}, {
		name: "vault_problem_list returns the problems and the checks", tool: "vault_problem_list",
		setup: func(h toolHost) {
			h.arranger.Problems = host.VaultProblems{Checks: []string{"parse", "ambiguous"}, Found: []domain.VaultProblem{
				{Path: "Rocks/Basalt.md", Kind: "parse", Detail: "the identifier is not valid"},
				{Path: "Minerals.md", Kind: "ambiguous", Detail: "two notes", Target: domain.ParseAddress("Comet"), Candidates: []string{"A/Comet.md", "B/Comet.md"}},
			}}
		},
		arguments: `{"checks":["parse","ambiguous"]}`,
		answer: `{"checks":["parse","ambiguous"],"problems":[
			{"path":"Rocks/Basalt.md","check":"parse","detail":"the identifier is not valid"},
			{"path":"Minerals.md","check":"ambiguous","detail":"two notes","address":"Comet","candidates":["A/Comet.md","B/Comet.md"]}]}`,
		calls: []testsupport.Call{{"GetProblems", []string{"parse", "ambiguous"}}},
	}}
}

func getLinkCases() []toolCase {
	return []toolCase{{
		name: "link_list returns the links in both directions", tool: "link_list",
		setup: func(h toolHost) {
			h.arranger.Links = []domain.ResolvedLink{{
				Link: domain.Link{Target: domain.ParseAddress("Granite"), Role: domain.RoleJump, Label: "cousin"},
				From: "Rocks/Basalt.md", To: "Rocks/Granite.md",
			}}
			h.arranger.Backlinks = []domain.ResolvedLink{{
				Link: domain.Link{Target: domain.ParseAddress("Basalt")}, From: "Minerals.md", IsAmbiguous: true,
			}}
		},
		arguments: `{"path":"Basalt"}`,
		answer: `{"path":"Rocks/Basalt.md",
			"links":[{"from":"Rocks/Basalt.md","to":"Rocks/Granite.md","address":"Granite","role":"jump","label":"cousin"}],
			"backlinks":[{"from":"Minerals.md","address":"Basalt","isAmbiguous":true}]}`,
	}, {
		name: "link_add sends every field and returns the error of each link", tool: "link_add",
		setup: func(h toolHost) {
			h.arranger.LinkResults = []host.LinkResult{{}, {Err: errors.New("a link needs somewhere to go")}}
		},
		arguments: `{"links":[
			{"from":"Rocks/Basalt.md","address":"Fossils","role":"jump","type":"source","label":"older","note":"shells in the lava"},
			{"from":"Minerals.md","address":"","role":"child"}]}`,
		answer: `{"results":[{"from":"Rocks/Basalt.md","address":"Fossils"},
			{"from":"Minerals.md","address":"","error":"a link needs somewhere to go"}]}`,
		calls: []testsupport.Call{{"AddLinks", []host.LinkAddition{
			{From: "Rocks/Basalt.md", Link: domain.Link{
				Target: domain.ParseAddress("Fossils"), Role: domain.RoleJump, Type: "source", Label: "older", Note: "shells in the lava",
				Marker: domain.MarkerNone,
			}},
			{From: "Minerals.md", Link: domain.Link{Target: domain.ParseAddress(""), Role: domain.RoleChild, Marker: domain.MarkerNone}},
		}}},
	}, {
		name: "link_update sends the change", tool: "link_update",
		arguments: `{"from":"Rocks/Basalt.md","address":"Minerals","role":"ref","type":"source","label":"made of","note":"its crystals"}`,
		answer:    `{"path":"Rocks/Basalt.md"}`,
		calls: []testsupport.Call{{
			"UpdateLinks", "Rocks/Basalt.md", domain.ParseAddress("Minerals"),
			domain.Link{Role: domain.RoleRef, Type: "source", Label: "made of", Note: "its crystals", Marker: domain.MarkerNone}, domain.FileStat{},
		}},
	}, {
		name: "link_remove sends the target and the role", tool: "link_remove",
		arguments: `{"from":"Rocks/Basalt.md","address":"Granite","role":"ref"}`, answer: `{"path":"Rocks/Basalt.md"}`,
		calls: []testsupport.Call{{"RemoveLinks", "Rocks/Basalt.md", domain.ParseAddress("Granite"), domain.RoleRef, domain.FileStat{}}},
	}}
}

func getVaultCases() []toolCase {
	return []toolCase{{
		name: "vault_get returns the vault named", tool: "vault_get", arguments: `{"vault":"Kitchen Garden"}`,
		answer: `{"id":"garden-vault","name":"Kitchen Garden","path":"/vaults/garden","noteCount":1}`,
	}, {
		name: "vault_get returns the vault of the call", tool: "vault_get", arguments: `{}`,
		answer: `{"id":"geology-vault","name":"Geology","path":"/vaults/geology","noteCount":4}`,
	}, {
		name: "vault_list marks the vault of the call and the missing one", tool: "vault_list", arguments: `{}`,
		answer: `{"vaults":[{"id":"geology-vault","name":"Geology","path":"/vaults/geology","isCurrent":true},
			{"id":"garden-vault","name":"Kitchen Garden","path":"/vaults/garden","isCurrent":false,"isMissing":true}]}`,
	}, {
		name: "vault_add adds the folder with the name", tool: "vault_add", arguments: `{"path":"/vaults/meadow","name":"Meadow"}`,
		answer: `{"id":"added-vault","name":"Meadow","path":"/vaults/meadow"}`,
		calls:  []testsupport.Call{{"AddVault", "/vaults/meadow", "Meadow"}},
	}, {
		name: "vault_rename renames the vault named", tool: "vault_rename", arguments: `{"vault":"Kitchen Garden","name":"Herbs"}`,
		answer: `{"id":"garden-vault","name":"Herbs","path":"/vaults/garden"}`,
		calls:  []testsupport.Call{{"RenameVault", domain.VaultID(gardenID), "Herbs"}},
	}, {
		name: "vault_open opens the vault named", tool: "vault_open", arguments: `{"vault":"/vaults/garden"}`,
		answer: `{"id":"garden-vault","name":"Kitchen Garden","path":"/vaults/garden"}`,
		calls:  []testsupport.Call{{"OpenVault", domain.VaultID(gardenID)}},
	}}
}

func getLibraryCases() []toolCase {
	score := 0.8
	return []toolCase{{
		name: "library_search returns the place of each passage", tool: "library_search",
		setup: func(h toolHost) {
			h.library.Results = []host.SearchResult{
				{Path: guidePath, Text: "The heron waits.", PlaceLabel: "page 2", Start: 6, Length: 16, Selector: `{"page":2,"boxes":[[0,0,1,1]]}`},
				{Path: "Rocks/Basalt.md", Text: "A volcanic rock.", Start: 9, Length: 16, MatchLine: 1},
				{Path: "library/Marsh.epub", Text: "Reeds.", PlaceLabel: "The Reed Beds", Length: 6, Selector: `{"cfi":"epubcfi(/6/4)"}`},
				{Path: "library/Talk.mp3", Text: "Welcome.", PlaceLabel: "00:00", Length: 8, Selector: `{"t":[0,4.5]}`},
			}
		},
		arguments: `{"query":"heron","kinds":["file","note"],"folder":"./library","limit":500}`,
		answer: `{"query":"heron","matches":[
			{"path":"library/Bird Guide.pdf","title":"Bird Guide","place":{"page":2},"text":"The heron waits.",
				"start":6,"length":16,"line":1,"uri":"numen:library%2FBird%20Guide.pdf?start=6&length=16"},
			{"path":"Rocks/Basalt.md","title":"Flood Basalt","text":"A volcanic rock.",
				"start":9,"length":16,"line":2,"uri":"numen:Rocks%2FBasalt.md?start=9&length=16"},
			{"path":"library/Marsh.epub","title":"Marsh","place":{"cfi":"epubcfi(/6/4)","chapter":"The Reed Beds"},"text":"Reeds.",
				"start":0,"length":6,"line":1,"uri":"numen:library%2FMarsh.epub?start=0&length=6"},
			{"path":"library/Talk.mp3","title":"Talk","place":{"positionSeconds":0,"endSeconds":4.5},"text":"Welcome.",
				"start":0,"length":8,"line":1,"uri":"numen:library%2FTalk.mp3?start=0&length=8"}]}`,
		calls: []testsupport.Call{{"SearchText", host.SearchResultQuery{
			Query: "heron", Limit: 500, PathPrefix: "library/", Kinds: []domain.SourceKind{domain.KindFile, domain.KindNote},
		}}},
	}, {
		name: "library_search looks for earlier messages of the chat of the call", tool: "library_search",
		setup: func(h toolHost) {
			h.library.Results = []host.SearchResult{{Title: "Atlas", Text: "wolves in the forest", Collection: &host.CollectionTarget{
				PluginID: chathistory.PluginID, Collection: chathistory.Collection, GroupID: chatID, SourceID: messageID,
				At: "2026-12-24T10:00:00Z", Author: "agent",
			}}}
		},
		arguments: `{"query":"wolves","kinds":["chat"],"includeCurrentChat":true}`,
		context:   map[string]string{"app/chatId": chatID, "app/run": "run-2"},
		answer: `{"query":"wolves","matches":[{"kind":"chat","chatId":"` + chatID + `","messageId":"` + messageID + `","author":"agent",
			"date":"2026-12-24T10:00:00Z","title":"Atlas","text":"wolves in the forest","uri":"numen://chat/` + chatID + `/` + messageID + `"}]}`,
		calls: []testsupport.Call{{"SearchText", host.SearchResultQuery{
			Query: "wolves", Kinds: []domain.SourceKind{"collection"}, CollectionFilter: &host.CollectionFilter{
				PluginID: chathistory.PluginID, Collection: chathistory.Collection, OnlyGroupID: chatID, BeforeRunID: "run-2",
			},
		}}},
	}, {
		name: "library_read returns the page and where the text goes on", tool: "library_read",
		setup: func(h toolHost) {
			page := []domain.TextSegment{{Text: "The heron ", Selector: `{"page":2}`}, {Text: "waits. ", Selector: `{"page":2}`}}
			h.library.Versions = host.TextVersionList{Live: guideText, Versions: []domain.TextVersion{
				{Path: guidePath, PluginID: "org.example.reader", Key: "page-text", Kind: "page-text"},
			}}
			h.library.Page = host.TextPage{Segments: []domain.TextSegment{
				{Text: "Dawn. ", Selector: `{"page":1}`}, page[0], page[1], {Text: "Nests.", Selector: `{"page":3}`},
			}}
			h.library.Range = host.TextRange{Segments: page, Start: 6, Size: 29}
		},
		arguments: `{"path":"library/Bird Guide.pdf","page":2}`,
		answer: `{"path":"library/Bird Guide.pdf","kind":"page-text","version":"org.example.reader/page-text","text":"The heron waits. ",
			"start":6,"length":17,"size":29,"nextStart":23,"ranges":[{"start":6,"length":17,"place":{"page":2}}]}`,
		calls: []testsupport.Call{{"ReadText", guidePath, guideText, ""}, {"ReadTextRange", guidePath, guideText, 6, 17}},
	}, {
		name: "library_query returns the first page", tool: "library_query",
		setup: func(h toolHost) {
			h.library.State = host.SearchState{ID: "search-1", TotalResults: 21, NextPageToken: "page-2", Results: []host.SearchResult{
				{Path: "books/Tides.pdf", Kind: "pdf", Title: "Tides", Text: "the tide turns", PlaceLabel: "page 3", Start: 40, Length: 20, Score: &score},
				{Path: "books/Moon.pdf", Kind: "pdf", Title: "Moon", IsWholeFile: true},
			}}
		},
		arguments: `{"query":"words(\"tide\")","wait":2}`,
		answer: `{"id":"search-1","isRunning":false,"isPartial":false,"isStale":false,"progress":{"step":""},"errors":[],"warnings":[],
			"totalResults":21,"nextPageToken":"page-2","results":[
			{"path":"books/Tides.pdf","kind":"pdf","title":"Tides","place":"page 3","text":"the tide turns",
				"uri":"numen:books%2FTides.pdf?start=40&length=20","score":0.8},
			{"path":"books/Moon.pdf","kind":"pdf","title":"Moon","uri":"numen:books%2FMoon.pdf","isWholeFile":true}]}`,
		calls: []testsupport.Call{
			{"StartSearch", host.SearchStart{Query: `words("tide")`, Priority: host.SearchPriorityInteractive}},
			{"GetSearch", "search-1", host.SearchRead{Wait: 2 * time.Second, PageSize: 20}},
		},
	}, {
		name: "library_query_results says how to go on with a running query", tool: "library_query_results",
		setup: func(h toolHost) {
			h.library.State = host.SearchState{
				ID: "search-1", IsRunning: true, IsPartial: true, IsStale: true, Step: "rerank", Warnings: []host.SearchWarning{{Message: "the index changed"}},
				Errors: []host.SearchProblem{{Line: 1, Column: 7, Message: "unknown name", Suggestion: "words"}},
			}
		},
		arguments: `{"id":"search-1","wait":0.5,"pageToken":"page-2"}`,
		answer: `{"id":"search-1","isRunning":true,"isPartial":true,"isStale":true,"progress":{"step":"rerank"},
			"errors":[{"line":1,"column":7,"message":"unknown name","suggestion":"words"}],"warnings":["the index changed"],"results":[],
			"totalResults":0,"message":"the query is still running: call library_query_results with the id"}`,
		calls: []testsupport.Call{{"GetSearch", "search-1", host.SearchRead{Wait: 500 * time.Millisecond, PageSize: 20, PageToken: "page-2"}}},
	}}
}

func TestEachToolReturnsItsWholeAnswerAndSendsItsCallsToTheHost(t *testing.T) {
	for _, c := range getToolCases() {
		t.Run(c.name, func(t *testing.T) {
			h := newToolHost(t)
			if c.setup != nil {
				c.setup(h)
			}
			arguments := strings.ReplaceAll(c.arguments, "HASH", domain.HashContent([]byte(h.vault.Notes[c.path])))

			answer, failure := h.call(t, tools.Call{VaultID: geologyID, Name: c.tool, Arguments: []byte(arguments), Context: c.context})

			if failure != "" {
				t.Fatalf("%s %s was rejected: %s", c.tool, arguments, failure)
			}
			if got := h.vault.Notes[c.path]; got != c.content {
				t.Errorf("%s contains %q, want %q", c.path, got, c.content)
			}
			want := strings.ReplaceAll(c.answer, "HASH", domain.HashContent([]byte(c.content)))
			if !reflect.DeepEqual(decode(t, answer), decode(t, []byte(want))) {
				t.Errorf("the answer is %s, want %s", answer, want)
			}
			if got := h.listCalls(); !reflect.DeepEqual(got, c.calls) {
				t.Errorf("the host got the calls %+v, want %+v", got, c.calls)
			}
		})
	}
}

func decode(t *testing.T, raw []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	return value
}
