package service_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/service"
)

// The invented vault: a note, a bird guide, a book and a recorded talk.
const (
	testVault = "marsh"
	notePath  = "notes/Heron.md"
	guidePath = "library/Bird Guide.pdf"
	bookPath  = "library/Marsh Book.epub"
	talkPath  = "recordings/Marsh Talk.mp3"
)

type windowTools struct {
	window   *testsupport.Window
	registry *tools.Registry
}

func newWindowTools(t *testing.T) windowTools {
	t.Helper()
	window := new(testsupport.Window)
	return windowTools{window: window, registry: newRegistry(t, service.Host{Window: window})}
}

func newRegistry(t *testing.T, on service.Host) *tools.Registry {
	t.Helper()
	registry := tools.New()
	if err := service.RegisterTools(registry, on); err != nil {
		t.Fatal(err)
	}
	return registry
}

func (w windowTools) call(t *testing.T, name, arguments string, callContext map[string]string, out any) (failure string) {
	t.Helper()
	res, err := w.registry.InvokeTool(t.Context(), tools.Call{
		VaultID: testVault, Name: name, Arguments: []byte(arguments), Context: callContext,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetError() != tools.ErrorCodeUnspecified {
		t.Fatalf("%s gave error code %v", name, res.GetError())
	}
	if res.GetResult().GetIsError() {
		if text := res.GetResult().GetText(); text != "" {
			return text
		}
		return "a tool error with no text"
	}
	if out != nil {
		if err := json.Unmarshal(res.GetResult().GetStructured(), out); err != nil {
			t.Fatalf("%s: %v in %s", name, err, res.GetResult().GetStructured())
		}
	}
	return ""
}

func (w windowTools) getToolInfo(t *testing.T, name string) *tools.ToolInfo {
	t.Helper()
	listed, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range listed.Tools {
		if info.GetName() == name {
			return info
		}
	}
	t.Fatalf("no tool %s is registered", name)
	return nil
}

// tabOutput is one tab as returned by a tool. Place is the raw JSON of the place key, nil where
// the key is absent.
type tabOutput struct {
	TabID    string          `json:"tabId"`
	Kind     string          `json:"kind"`
	Path     string          `json:"path"`
	Title    string          `json:"title"`
	Place    json.RawMessage `json:"place"`
	IsActive bool            `json:"isActive"`
}

type tabsOutput struct {
	Tabs        []tabOutput `json:"tabs"`
	ActiveTabID string      `json:"activeTabId"`
}

func requirePlace(t *testing.T, what string, place json.RawMessage, want string) {
	t.Helper()
	if want == "" {
		if place != nil {
			t.Errorf("%s has the place %s, want none", what, place)
		}
		return
	}
	var got, wanted map[string]any
	if err := json.Unmarshal(place, &got); err != nil {
		t.Errorf("%s has the place %s, want %s", what, place, want)
		return
	}
	if err := json.Unmarshal([]byte(want), &wanted); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wanted) {
		t.Errorf("%s has the place %s, want %s", what, place, want)
	}
}

func TestNoteFocusDescriptionExplainsWhenToMoveTheWindow(t *testing.T) {
	w := newWindowTools(t)
	description := w.getToolInfo(t, "note_focus").GetDescription()
	for _, want := range []string{"neighborhood", "asked to be taken to a note", "Talking about one is not asking", "read the note for its content"} {
		if !strings.Contains(description, want) {
			t.Errorf("the description of note_focus does not contain %q: %s", want, description)
		}
	}
	sourceDescription := w.getToolInfo(t, "source_focus").GetDescription()
	for _, want := range []string{"a search of the library returns", "start", "length", "first", "Talking about a passage is not asking"} {
		if !strings.Contains(sourceDescription, want) {
			t.Errorf("the description of source_focus does not contain %q: %s", want, sourceDescription)
		}
	}
}

func TestNoteFocusReturnsTheFocusedNoteAndMovesTheWindowToIt(t *testing.T) {
	w := newWindowTools(t)
	w.window.Note = host.FocusedNote{Path: notePath, Title: "Gray Heron", ID: "01H7X1234567890ABCDEFGHJKM"}
	var out struct {
		Note struct {
			Path  string `json:"path"`
			Title string `json:"title"`
			ID    string `json:"id"`
		} `json:"note"`
	}
	if failure := w.call(t, "note_focus", `{"path":"notes/Heron.md"}`, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	if out.Note.Path != notePath || out.Note.Title != "Gray Heron" || out.Note.ID != "01H7X1234567890ABCDEFGHJKM" {
		t.Errorf("note %+v", out.Note)
	}
	if focused := w.window.FocusedNotes; !slices.Equal(focused, []string{notePath}) {
		t.Errorf("the window received a call to focus %v", focused)
	}
}

func TestSourceFocusPassesSpansAndReturnsPathAndCount(t *testing.T) {
	w := newWindowTools(t)
	var out struct {
		Path           string `json:"path"`
		HighlightCount *int   `json:"highlightCount"`
	}
	arguments := `{"path":"library/Bird Guide.pdf","spans":[{"start":1500,"length":80},{"start":400,"length":700}]}`
	if failure := w.call(t, "source_focus", arguments, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	if out.Path != guidePath || out.HighlightCount == nil || *out.HighlightCount != 2 {
		t.Errorf("returned %+v", out)
	}
	want := []testsupport.FocusRequest{{Path: guidePath, Spans: []host.ByteSpan{{Start: 1500, Length: 80}, {Start: 400, Length: 700}}}}
	if got := w.window.FocusedFiles; !reflect.DeepEqual(got, want) {
		t.Errorf("the window received %+v, want %+v", got, want)
	}
}

func TestSourceFocusWithNoSpansOpensTheFileAtItsBeginning(t *testing.T) {
	w := newWindowTools(t)
	var out struct {
		Path           string `json:"path"`
		HighlightCount *int   `json:"highlightCount"`
	}
	if failure := w.call(t, "source_focus", `{"path":"library/Bird Guide.pdf"}`, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	if out.Path != guidePath || out.HighlightCount == nil || *out.HighlightCount != 0 {
		t.Errorf("returned %+v", out)
	}
	got := w.window.FocusedFiles
	if len(got) != 1 || got[0].Path != guidePath || len(got[0].Spans) != 0 {
		t.Errorf("the window received %+v", got)
	}
}

func (w windowTools) readTabs(t *testing.T, tabs []host.OpenTab, activeID string) tabsOutput {
	t.Helper()
	w.window.Tabs, w.window.ActiveID = tabs, activeID
	var out tabsOutput
	if failure := w.call(t, "window_tab_list", `{}`, nil, &out); failure != "" {
		t.Fatal(failure)
	}
	return out
}

func TestWindowTabListReturnsTheTabsOfTheWindow(t *testing.T) {
	w := newWindowTools(t)
	out := w.readTabs(t, []host.OpenTab{
		{ID: "tab-1", Kind: "note", Path: notePath, Title: "Gray Heron"},
		{ID: "tab-2", Kind: "reader:reader-pdf", Path: guidePath, Title: "Bird Guide", Place: `{"page":4,"pageCount":120}`},
	}, "tab-2")

	if len(out.Tabs) != 2 || out.ActiveTabID != "tab-2" {
		t.Fatalf("returned %+v", out)
	}
	first, second := out.Tabs[0], out.Tabs[1]
	if first.TabID != "tab-1" || first.Kind != "note" || first.Path != notePath || first.Title != "Gray Heron" || first.IsActive {
		t.Errorf("the first tab is %+v", first)
	}
	requirePlace(t, "the note tab", first.Place, "")
	if second.TabID != "tab-2" || second.Path != guidePath || !second.IsActive {
		t.Errorf("the second tab is %+v", second)
	}
	requirePlace(t, "the PDF tab", second.Place, `{"page":4,"pageCount":120}`)
}

func TestWindowTabListReturnsThePlaceTheReaderReported(t *testing.T) {
	for name, tc := range map[string]struct {
		tab  host.OpenTab
		want string
	}{
		"a page of a PDF and its page count": {
			host.OpenTab{Kind: "reader:reader-pdf", Path: guidePath, Place: `{"page":4,"pageCount":120}`}, `{"page":4,"pageCount":120}`,
		},
		"a page of a PDF with no page count": {
			host.OpenTab{Kind: "reader:reader-pdf", Path: guidePath, Place: `{"page":4}`}, `{"page":4}`,
		},
		"a recording at a time": {
			host.OpenTab{Kind: "recording", Path: talkPath, Place: `{"positionSeconds":66.5}`}, `{"positionSeconds":66.5}`,
		},
		"a recording at its beginning": {
			host.OpenTab{Kind: "recording", Path: talkPath, Place: `{"positionSeconds":0}`}, `{"positionSeconds":0}`,
		},
		"a recording past an hour": {
			host.OpenTab{Kind: "recording", Path: talkPath, Place: `{"positionSeconds":3723.9}`}, `{"positionSeconds":3723.9}`,
		},
		"a place of an EPUB and its chapter": {
			host.OpenTab{Kind: "reader:reader-epub", Path: bookPath, Place: `{"cfi":"epubcfi(/6/4!/4/2/1:0)","chapter":"The Reed Beds"}`},
			`{"cfi":"epubcfi(/6/4!/4/2/1:0)","chapter":"The Reed Beds"}`,
		},
		"a place of an EPUB with no chapter": {
			host.OpenTab{Kind: "reader:reader-epub", Path: bookPath, Place: `{"cfi":"epubcfi(/6/6!/4/12/1:0)"}`}, `{"cfi":"epubcfi(/6/6!/4/12/1:0)"}`,
		},
		"the place of a tab of any kind": {
			host.OpenTab{Kind: "plex", Path: guidePath, Place: `{"page":7}`}, `{"page":7}`,
		},
		"a note tab whose kind reports no place": {host.OpenTab{Kind: "note", Path: notePath}, ""},
		"a place that is an empty JSON object":   {host.OpenTab{Kind: "note", Path: notePath, Place: "{}"}, ""},
		"a place with none of the fields of a reader place": {
			host.OpenTab{Kind: "plex", Path: guidePath, Place: `{"zoom":2}`}, "",
		},
		"a place whose page is not a number": {
			host.OpenTab{Kind: "reader:reader-pdf", Path: guidePath, Place: `{"page":"seven"}`}, "",
		},
		"a place that is not JSON": {
			host.OpenTab{Kind: "reader:reader-pdf", Path: guidePath, Place: "page 4"}, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWindowTools(t)
			tab := tc.tab
			tab.ID = "tab-1"
			out := w.readTabs(t, []host.OpenTab{tab}, "tab-1")
			if len(out.Tabs) != 1 {
				t.Fatalf("returned %+v, want one tab", out.Tabs)
			}
			requirePlace(t, "the tab", out.Tabs[0].Place, tc.want)
		})
	}
}

func TestWindowTabListMarksATabWithoutAnIDInactive(t *testing.T) {
	w := newWindowTools(t)
	out := w.readTabs(t, []host.OpenTab{{ID: "", Kind: "note", Path: notePath, Title: "Gray Heron"}}, "")
	if len(out.Tabs) != 1 || out.Tabs[0].IsActive {
		t.Errorf("returned %+v, want one inactive tab", out)
	}
}

func TestAWindowToolReportsAHostErrorAsAToolError(t *testing.T) {
	for name, arguments := range map[string]string{
		"window_tab_list":     `{}`,
		"window_tab_activate": `{"tabId":"tab-2"}`,
		"note_focus":          `{"path":"notes/Heron.md"}`,
		"source_focus":        `{"path":"library/Bird Guide.pdf"}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWindowTools(t)
			w.window.Err = errors.New("window bus failed")

			if failure := w.call(t, name, arguments, nil, nil); !strings.Contains(failure, "window bus failed") {
				t.Errorf("the tool error is %q, want window bus failed", failure)
			}
		})
	}
}
