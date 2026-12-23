package service

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

// webTools is the tools of the plugin in a world whose device holds an identity and, once signed in, a session.
type webTools struct {
	world
	registry *tools.Registry
}

func newWebTools(t *testing.T, tokens ...string) webTools {
	t.Helper()
	w := newWorld(t, tokens...)
	registry, err := newTools(nil, w.settings, w.built.offer, w.built.web)
	if err != nil {
		t.Fatal(err)
	}
	return webTools{world: w, registry: registry}
}

func (w webTools) listEffects(t *testing.T) map[string]tools.Effect {
	t.Helper()
	listing, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	effects := map[string]tools.Effect{}
	for _, one := range listing.Tools {
		effects[one.GetName()] = one.GetEffect()
	}
	return effects
}

func (w webTools) invoke(t *testing.T, name, arguments string) *tools.CallResult {
	t.Helper()
	response, err := w.registry.InvokeTool(t.Context(), tools.Call{Name: name, Arguments: []byte(arguments)})
	if err != nil {
		t.Fatal(err)
	}
	if response.GetError() != tools.ErrorCodeUnspecified {
		t.Fatalf("%s was answered %+v", name, response)
	}
	return response.GetResult()
}

func searchTea(t *testing.T, w webTools) (api.WebSearchOutput, *tools.CallResult) {
	t.Helper()
	result := w.invoke(t, "web_search", `{"queries":["green tea"," coffee beans ",""]}`)
	var out api.WebSearchOutput
	if !result.IsError {
		if err := json.Unmarshal(result.Structured, &out); err != nil {
			t.Fatal(err)
		}
	}
	return out, result
}

func TestTheWebToolsAreOfferedOnceSignedInWithTranscriptionOff(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.built.offer.Check(t.Context())
	if effects := w.listEffects(t); len(effects) != 0 {
		t.Fatalf("a device that never used Compute is offered %v, want nothing", effects)
	}

	w.useCompute(t)

	effects := w.listEffects(t)
	if effects["web_search"] != tools.ReadOnly || effects["web_fetch"] != tools.ReadOnly {
		t.Errorf("with transcription off and a session the tools are %v, want web_search and web_fetch that only read", effects)
	}
	if _, isListed := effects["transcript_create"]; isListed {
		t.Error("transcript_create is listed with transcription off")
	}
}

func TestTheWebToolsTellTheAgentToBatchTheQueriesAndListTheSources(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.useCompute(t)

	listing, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	instructions := map[string][]string{}
	for _, one := range listing.Tools {
		instructions[one.GetName()] = one.GetInstructions()
	}
	batch := "Put up to 5 queries in one web_search call and never call web_search in parallel: each call is billed."
	if !slices.Contains(instructions["web_search"], batch) {
		t.Errorf("web_search instructs %q, want %q", instructions["web_search"], batch)
	}
	for _, name := range []string{"web_search", "web_fetch"} {
		if !slices.ContainsFunc(instructions[name], func(one string) bool { return strings.Contains(one, "section Sources") }) {
			t.Errorf("%s instructs %q, want the sentence about Sources", name, instructions[name])
		}
	}
}

func TestASearchSendsTheQueriesAsOneFastSearchAndNumbersTheResults(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.stand.SetSearchResults(
		fakecompute.SearchResult{Title: "Green tea", URL: "https://example.org/tea", Snippet: " Leaves of the tea plant. ", Date: "2026-03-01", LastUpdated: ""},
		fakecompute.SearchResult{Title: "Coffee beans", URL: "https://example.org/coffee", Snippet: "Seeds of the coffee plant.", Date: "", LastUpdated: "2026-04-02"},
	)
	w.useCompute(t)

	out, result := searchTea(t, w)

	if result.IsError {
		t.Fatalf("the search failed: %s", result.Text)
	}
	want := []api.WebSearchResult{
		{Number: 1, Title: "Green tea", URL: "https://example.org/tea", Date: "2026-03-01", Snippet: "Leaves of the tea plant."},
		{Number: 2, Title: "Coffee beans", URL: "https://example.org/coffee", Date: "2026-04-02", Snippet: "Seeds of the coffee plant."},
	}
	if !slices.Equal(out.Results, want) {
		t.Errorf("the search answered %+v, want %+v", out.Results, want)
	}
	sent := w.stand.ListSearchRequests()
	if len(sent) != 1 {
		t.Fatalf("the server got %d searches, want one", len(sent))
	}
	var body map[string]any
	if err := json.Unmarshal(sent[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	wantBody := `{"max_results":5,"max_tokens_per_page":256,"query":["green tea","coffee beans"],"search_type":"fast"}`
	got, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != wantBody {
		t.Errorf("the search body is %s, want %s", got, wantBody)
	}
}

func TestASearchOfMoreThanFiveQueriesAsksNoServer(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.useCompute(t)

	result := w.invoke(t, "web_search", `{"queries":["a","b","c","d","e","f"]}`)

	if !result.IsError || !strings.Contains(result.Text, "at most 5 search queries") {
		t.Errorf("six queries were answered %+v, want an error that names the bound", result)
	}
	if sent := w.stand.ListSearchRequests(); len(sent) != 0 {
		t.Errorf("the server got %d searches, want none", len(sent))
	}
}

func TestAFetchReturnsThePageWithItsTextShortened(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.stand.SetPages(fakecompute.Page{URL: "https://example.org/tea", Title: "Green tea", Markdown: strings.Repeat("ä", 14001)})
	w.useCompute(t)

	result := w.invoke(t, "web_fetch", `{"url":"https://example.org/tea"}`)

	var out api.WebFetchOutput
	if result.IsError || json.Unmarshal(result.Structured, &out) != nil {
		t.Fatalf("the fetch answered %+v", result)
	}
	wantText := strings.Repeat("ä", 14000) + "\n[truncated]"
	if out.Title != "Green tea" || out.URL != "https://example.org/tea" || out.Text != wantText {
		t.Errorf("the fetch answered %q at %q with %d bytes of text, want the title, the address and the text cut", out.Title, out.URL, len(out.Text))
	}
	if sent := w.stand.ListContextRequests(); len(sent) != 1 || !slices.Equal(sent[0].URLs, []string{"https://example.org/tea"}) {
		t.Errorf("the server got %+v, want one reading of the page", sent)
	}
}

func TestAPageTheServerCannotReadIsAnErrorWithItsReason(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.useCompute(t)

	result := w.invoke(t, "web_fetch", `{"url":"https://example.org/missing"}`)

	if !result.IsError || !strings.Contains(result.Text, "https://example.org/missing could not be read: crawl_failed") {
		t.Errorf("a page the server cannot read was answered %+v, want an error with the reason", result)
	}
}

func TestAFetchOfAnAddressThatIsNotHTTPAsksNoServer(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.useCompute(t)

	result := w.invoke(t, "web_fetch", `{"url":"file:///etc/passwd"}`)

	if !result.IsError || len(w.stand.ListContextRequests()) != 0 {
		t.Errorf("a file address was answered %+v after %d readings, want an error and none", result, len(w.stand.ListContextRequests()))
	}
}

func TestASearchAtTheLimitTellsTheAgentWhenItEndsAndReportsTheLimit(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.stand.SetTokenLimit(0)
	w.useCompute(t)

	_, result := searchTea(t, w)

	if !result.IsError || !strings.Contains(result.Text, "the monthly limit is reached until 2027-01-01") {
		t.Errorf("a search at the limit was answered %+v, want an error with the end of the limit", result)
	}
	if texts := listHealthTexts(w.world); !slices.Equal(texts, []string{monthlyLimit}) {
		t.Errorf("the health items are %q, want the monthly limit", texts)
	}
}

func TestAFailureOfTheProviderIsAnErrorWithoutTheLimit(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.stand.SetWebFailure(http.StatusTooManyRequests)
	w.useCompute(t)

	_, result := searchTea(t, w)

	if !result.IsError || !strings.Contains(result.Text, "429") {
		t.Errorf("a refusal of the provider was answered %+v, want an error with its status", result)
	}
	if texts := listHealthTexts(w.world); len(texts) != 0 {
		t.Errorf("the health items are %q, want none", texts)
	}
}

func TestASearchSignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	w := newWebTools(t, "session-1", "session-2")
	w.useCompute(t)
	w.stand.SetToken("session-2")

	_, result := searchTea(t, w)

	if result.IsError || w.signIn.CountSignIns() != 2 || len(w.stand.ListSearchRequests()) != 1 {
		t.Errorf("the search answered %+v after %d sign-ins, want an answer after a second sign-in", result, w.signIn.CountSignIns())
	}
}

func TestTheWebToolsStayWithTranscriptionOn(t *testing.T) {
	w := newWebTools(t, "session-1")
	w.settings.Apply(map[string]string{
		hostsettings.SettingServer: w.standURL + "/", hostsettings.SettingSignInServer: w.signIn.URL,
		hostsettings.SettingOfferTranscriptionToAgent: "true",
	})
	w.useCompute(t)

	effects := w.listEffects(t)
	if len(effects) != 3 || effects["web_search"] != tools.ReadOnly || effects["transcript_create"] != tools.ReadWrite {
		t.Errorf("with transcription on the tools are %v, want transcript_create, web_search and web_fetch", effects)
	}
}
