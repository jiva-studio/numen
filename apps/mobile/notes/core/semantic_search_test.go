package core_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

// searchCapability is the capability the window finds the plugin of semantic search by.
const searchCapability = "search.source"

// searchPlugin is the plugin of semantic search built into the phone.
const searchPlugin = "md.numen.engines.embeddings"

// computeConnection is the connection to Numen Compute the phone detects.
const computeConnection = "md.numen.compute/numen-compute/Numen Compute"

// heronNote is a note long enough to be embedded.
const heronNote = "# Heron\n\nThe heron stands still in the shallow water by the reeds at dawn.\n"

// phoneClients are the services of the core the window of the phone calls.
type phoneClients struct {
	settings numenv1connect.SettingsServiceClient
	recipes  numenv1connect.VectorRecipeServiceClient
	search   numenv1connect.SearchServiceClient
	calls    numenv1connect.ConnectionCallServiceClient
}

func newPhoneClients(p *phone) phoneClients {
	client := &http.Client{Transport: bearerTransport{token: p.core.Token()}}
	url := fmt.Sprintf("http://127.0.0.1:%d", p.port)
	return phoneClients{
		settings: numenv1connect.NewSettingsServiceClient(client, url),
		recipes:  numenv1connect.NewVectorRecipeServiceClient(client, url),
		search:   numenv1connect.NewSearchServiceClient(client, url),
		calls:    numenv1connect.NewConnectionCallServiceClient(client, url),
	}
}

func findSearchPlugin(ctx context.Context, t *testing.T, clients phoneClients) *v1.PluginInfo {
	t.Helper()
	answer, err := clients.settings.GetSettings(ctx, connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	for _, plugin := range answer.Msg.GetPlugins() {
		if slices.Contains(plugin.GetCapabilities(), searchCapability) {
			return plugin
		}
	}
	t.Fatalf("no plugin of the phone has %s: %v", searchCapability, answer.Msg.GetPlugins())
	return nil
}

func writeSearchSettings(ctx context.Context, t *testing.T, clients phoneClients, pluginID string, values map[string]any) {
	t.Helper()
	var settings []*v1.Setting
	for key, value := range values {
		text, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		settings = append(settings, &v1.Setting{KeyPath: []string{pluginID, key}, Value: string(text)})
	}
	if _, err := clients.settings.WriteSettings(ctx, connect.NewRequest(&v1.WriteSettingsRequest{Settings: settings})); err != nil {
		t.Fatalf("WriteSettings: %v", err)
	}
}

func findPaths(ctx context.Context, t *testing.T, clients phoneClients, query string, mode v1.SearchMode) []string {
	t.Helper()
	answer, err := clients.search.SearchText(ctx, connect.NewRequest(&v1.SearchTextRequest{Query: query, Mode: mode}))
	if err != nil {
		t.Fatalf("searching %q: %v", query, err)
	}
	var paths []string
	for _, result := range answer.Msg.GetResults() {
		paths = append(paths, result.GetPath())
	}
	return paths
}

func waitFor(ctx context.Context, t *testing.T, what string, isDone func() bool) {
	t.Helper()
	for !isDone() {
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for %s: %v", what, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func hasQueryEmbedded(requests []fakecompute.EmbedRequest) bool {
	return slices.ContainsFunc(requests, func(request fakecompute.EmbedRequest) bool {
		return slices.ContainsFunc(request.Input, func(text string) bool { return strings.HasPrefix(text, "query: ") })
	})
}

func findComputeRow(ctx context.Context, t *testing.T, clients phoneClients) *v1.CallRow {
	t.Helper()
	var rows []*v1.CallRow
	waitFor(ctx, t, "the connection to Numen Compute", func() bool {
		listed, err := clients.calls.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: llm.OperationEmbed}))
		if err != nil {
			t.Fatalf("ListRows: %v", err)
		}
		rows = listed.Msg.GetRows()
		return len(rows) > 0
	})
	if len(rows) != 1 || rows[0].GetConnectionName() != "Numen Compute" {
		t.Fatalf("the rows of %s are %v, want the one of Numen Compute", llm.OperationEmbed, rows)
	}
	return rows[0]
}

func turnSemanticSearchOn(ctx context.Context, t *testing.T, clients phoneClients, pluginID string, row *v1.CallRow) {
	t.Helper()
	writeSearchSettings(ctx, t, clients, pluginID, map[string]any{
		"enabled":     true,
		"source":      "connection",
		"connections": []map[string]string{{"connection": row.GetConnectionId()}},
	})
}

func hasCurrentVectors(ctx context.Context, t *testing.T, clients phoneClients, width int) bool {
	t.Helper()
	listed, err := clients.recipes.ListVectorRecipes(ctx, connect.NewRequest(&v1.ListVectorRecipesRequest{}))
	if err != nil {
		t.Fatalf("ListVectorRecipes: %v", err)
	}
	return slices.ContainsFunc(listed.Msg.GetRecipes(), func(recipe *v1.VectorRecipe) bool {
		return recipe.GetIsCurrent() && int(recipe.GetWidth()) == width && recipe.GetSize() > 0
	})
}

func waitForQueryEmbedded(ctx context.Context, t *testing.T, clients phoneClients, stand computeStandIn) {
	t.Helper()
	waitFor(ctx, t, "the query embedded by Numen Compute", func() bool {
		findPaths(ctx, t, clients, "a bird by the water", v1.SearchMode_SEARCH_MODE_HYBRID)
		return hasQueryEmbedded(stand.compute.ListEmbedRequests())
	})
}

// The person turns semantic search on from the window: the window finds the plugin of semantic search by its
// capability, writes the connection to Numen Compute that the phone detects, and the phone embeds its notes and the
// query through Compute without a new start. Before, it embeds nothing; turned off again, search finds by the words
// and sends Compute nothing.
func TestTheWindowTurnsSemanticSearchOnThroughNumenCompute(t *testing.T) {
	const paraphrase = "wetland wildlife"
	stand := startComputeStandIn(t)
	model := embedding.GetComputeModel()
	stand.compute.SetModel(model.Name, model.Dimensions)
	stand.compute.SetVectorizer(func(text string, width int) []float32 {
		vector := make([]float32, width)
		if strings.Contains(text, paraphrase) || strings.Contains(text, "heron stands still") {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		return vector
	})
	p, _ := startPhoneOnCompute(t, stand)
	clients := newPhoneClients(p)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	if err := os.WriteFile(filepath.Join(p.dir, "vault", "Heron.md"), []byte(heronNote), 0o644); err != nil {
		t.Fatal(err)
	}

	plugin := findSearchPlugin(ctx, t, clients)
	if !plugin.GetIsOffByDefault() {
		t.Fatal("semantic search is on before the person turns it on")
	}
	waitFor(ctx, t, "the note found by its words", func() bool {
		return slices.Contains(findPaths(ctx, t, clients, "heron", v1.SearchMode_SEARCH_MODE_HYBRID), "Heron.md")
	})
	if sent := stand.compute.ListEmbedRequests(); len(sent) != 0 {
		t.Fatalf("Numen Compute got %d embed requests while semantic search is off", len(sent))
	}

	turnSemanticSearchOn(ctx, t, clients, plugin.GetId(), findComputeRow(ctx, t, clients))
	waitFor(ctx, t, "the vectors of Numen Compute", func() bool { return hasCurrentVectors(ctx, t, clients, model.Dimensions) })
	if found := findPaths(ctx, t, clients, paraphrase, v1.SearchMode_SEARCH_MODE_WORDS); len(found) != 0 {
		t.Fatalf("searching by words found %v, want no matches for %q", found, paraphrase)
	}
	waitFor(ctx, t, "the note found by meaning", func() bool {
		return slices.Contains(findPaths(ctx, t, clients, paraphrase, v1.SearchMode_SEARCH_MODE_MEANING), "Heron.md")
	})
	if !hasQueryEmbedded(stand.compute.ListEmbedRequests()) {
		t.Fatal("Numen Compute did not embed the search query")
	}

	writeSearchSettings(ctx, t, clients, plugin.GetId(), map[string]any{"enabled": false})
	waitFor(ctx, t, "a search that does not reach Numen Compute", func() bool {
		sent := len(stand.compute.ListEmbedRequests())
		findPaths(ctx, t, clients, "a bird by the water", v1.SearchMode_SEARCH_MODE_HYBRID)
		return len(stand.compute.ListEmbedRequests()) == sent
	})
	if found := findPaths(ctx, t, clients, "heron", v1.SearchMode_SEARCH_MODE_HYBRID); !slices.Contains(found, "Heron.md") {
		t.Errorf("with semantic search off, searching heron found %v, want Heron.md", found)
	}
}

// With semantic search on and the monthly limit of Numen Compute reached, a search finds a note by its words, and the
// phone reports the limit once.
func TestANoteIsFoundByItsWordsAtTheMonthlyLimit(t *testing.T) {
	stand := startComputeStandIn(t)
	model := embedding.GetComputeModel()
	stand.compute.SetModel(model.Name, model.Dimensions)
	stand.compute.SetLimitCode(fakecompute.LimitReached)
	p, _ := startPhoneOnCompute(t, stand)
	clients := newPhoneClients(p)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	if err := os.WriteFile(filepath.Join(p.dir, "vault", "Heron.md"), []byte(heronNote), 0o644); err != nil {
		t.Fatal(err)
	}

	turnSemanticSearchOn(ctx, t, clients, findSearchPlugin(ctx, t, clients).GetId(), findComputeRow(ctx, t, clients))
	waitFor(ctx, t, "an embedding Numen Compute refuses", func() bool { return len(stand.compute.ListEmbedRequests()) > 0 })

	waitFor(ctx, t, "the note found by its words", func() bool {
		return slices.Contains(findPaths(ctx, t, clients, "heron", v1.SearchMode_SEARCH_MODE_HYBRID), "Heron.md")
	})
	expectMonthlyLimit(ctx, t, p)
}

// Semantic search turned on through Numen Compute on a phone without an identity creates the identity at its first
// embedding, without a screen of the identity, and embeds the notes through Compute.
func TestSemanticSearchThroughComputeCreatesTheIdentityAtItsFirstEmbedding(t *testing.T) {
	stand := startComputeStandIn(t)
	model := embedding.GetComputeModel()
	stand.compute.SetModel(model.Name, model.Dimensions)
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(
		`{"v":1,%q:{"server":%q,"signInServer":%q},%q:{"enabled":true,"source":"connection","connections":[{"connection":%q}]}}`,
		computePlugin, stand.url, stand.signIn.URL, searchPlugin, computeConnection,
	))
	p := startPhone(t, dir, newMemoryKeyVault())
	p.setPermission(t, "allowed")
	clients := newPhoneClients(p)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	if err := os.WriteFile(filepath.Join(p.dir, "vault", "Heron.md"), []byte(heronNote), 0o644); err != nil {
		t.Fatal(err)
	}

	waitFor(ctx, t, "the vectors of Numen Compute", func() bool { return hasCurrentVectors(ctx, t, clients, model.Dimensions) })
	waitForQueryEmbedded(ctx, t, clients, stand)
	if p.getAccountFingerprint(t) == "" {
		t.Error("the phone has no identity after the first embedding through Numen Compute")
	}
}

// The window of the phone reads and writes only whether semantic search is on, the connection it embeds through, and
// the settings its settings screen lists.
func TestThePhoneReadsAndWritesOnlyTheSettingsItShows(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	clients := newPhoneClients(p)
	plugin := findSearchPlugin(t.Context(), t, clients)

	answer, err := clients.settings.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	isShown := readShownSettings(t, plugin.GetId())
	if answer.Msg.GetPath() != "" {
		t.Errorf("GetSettings answered the path %q", answer.Msg.GetPath())
	}
	for _, one := range answer.Msg.GetPlugins() {
		for _, setting := range one.GetSettings() {
			if !isShown(one.GetId(), setting.GetKey()) {
				t.Errorf("GetSettings declared the setting %s of %s", setting.GetKey(), one.GetId())
			}
		}
	}
	var owners map[string]map[string]any
	if err := json.Unmarshal([]byte(answer.Msg.GetSettingsJson()), &owners); err != nil {
		t.Fatal(err)
	}
	for owner, values := range owners {
		for key := range values {
			if !isShown(owner, key) {
				t.Errorf("GetSettings answered the setting %s of %s", key, owner)
			}
		}
	}

	for _, path := range [][]string{
		{plugin.GetId(), "model"},
		{"md.numen.sync", "server"},
		{"md.numen.compute", "server"},
		{"app", "theme"},
	} {
		status, body := p.send(t, numenv1connect.SettingsServiceWriteSettingsProcedure, map[string]any{
			"settings": []map[string]any{{"keyPath": path, "value": `"example"`}},
		}, true)
		if status != http.StatusForbidden {
			t.Errorf("writing %v answered %d: %s", path, status, body)
		}
	}
	status, body := p.send(t, numenv1connect.SettingsServiceWriteSettingsProcedure, map[string]any{
		"settings": []map[string]any{{"keyPath": []string{"md.numen.sync", "downloadOnDemand"}, "value": "false"}},
	}, true)
	if status != http.StatusOK || !strings.Contains(string(body), `\"downloadOnDemand\":false`) {
		t.Errorf("writing whether big files stay in the cloud answered %d: %s", status, body)
	}
	for _, procedure := range []string{
		numenv1connect.SettingsServiceChoosePluginPathProcedure,
		numenv1connect.SettingsServiceWatchSettingsProcedure,
	} {
		if status, body := p.send(t, procedure, map[string]any{}, true); status != http.StatusNotFound {
			t.Errorf("%s answered %d: %s", procedure, status, body)
		}
	}
	if status, _ := p.send(t, numenv1connect.SettingsServiceGetSettingsProcedure, map[string]any{}, false); status == http.StatusOK {
		t.Error("GetSettings answered a caller without the token")
	}
}

func readShownSettings(t *testing.T, searchID string) func(owner, key string) bool {
	t.Helper()
	text, err := os.ReadFile("../ui/src/pages/settings/sections.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Sections []struct {
			Groups []struct {
				Settings []struct {
					Setting string `json:"setting"`
				} `json:"settings"`
			} `json:"groups"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	shown := []string{searchID + "/enabled", searchID + "/source", searchID + "/connections"}
	for _, section := range file.Sections {
		for _, group := range section.Groups {
			for _, one := range group.Settings {
				shown = append(shown, one.Setting)
			}
		}
	}
	return func(owner, key string) bool { return slices.Contains(shown, owner+"/"+key) }
}
