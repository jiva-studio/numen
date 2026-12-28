package service

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
)

func newTwoVaults(t *testing.T) *testsupport.Spaces {
	t.Helper()
	chemistry := newTinySpace(t, "Chemistry")
	chemistry.Texts.SetVersions("tiny.pdf", domain.TextVersion{Path: "tiny.pdf", PluginID: testsupport.PluginID, Key: "layer"})
	chemistry.Texts.SetPages("tiny.pdf", []domain.TextSegment{{Text: "Alpha", Selector: `{"page":2,"boxes":[[0.125,0.25,0.5,0.75]]}`}})
	return testsupport.NewSpaces(testsupport.NewSpace("Physics"), chemistry)
}

func checkAskedVault(t *testing.T, spaces *testsupport.Spaces, want domain.VaultID) {
	t.Helper()
	if asked := slices.Compact(spaces.TakeAskedIDs()); !slices.Equal(asked, []domain.VaultID{want}) {
		t.Errorf("the vaults asked for are %q, want %q only", asked, want)
	}
}

func postAPI(t *testing.T, documents *DocumentServer, method, vault, body string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "token"}, func(s *server.Server) error {
		return documents.Mount(s.NewAPI(api.Service))
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+api.Service+"/"+method, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer token")
	if vault != "" {
		req.Header.Set("Numen-Vault", vault)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestGetHighlightsReadsTheTextOfTheVaultTheRequestNames(t *testing.T) {
	spaces := newTwoVaults(t)
	documents := NewDocumentServer(newReader(t, spaces), func(string, error) {})

	answer := postAPI(t, documents, "GetHighlights", "Chemistry", `{"path":"tiny.pdf","ranges":[{"start":0,"end":4}]}`)

	want := `{"runs":[{"places":[{"page":1,"rects":[{"minX":0.125,"minY":0.25,"maxX":0.5,"maxY":0.75}]}]}]}`
	if got := strings.TrimSpace(answer.Body.String()); answer.Code != http.StatusOK || got != want {
		t.Errorf("GetHighlights answered %d %s, want %s", answer.Code, got, want)
	}
	checkAskedVault(t, spaces, "Chemistry")
}

func TestGetDocumentOpensTheFileOfTheVaultTheRequestNames(t *testing.T) {
	spaces := newTwoVaults(t)
	documents := NewDocumentServer(newReader(t, spaces), func(string, error) {})

	answer := postAPI(t, documents, "GetDocument", "Chemistry", `{"path":"tiny.pdf"}`)

	if answer.Code != http.StatusOK || strings.Count(answer.Body.String(), `"width":`) != 2 {
		t.Errorf("GetDocument in Chemistry = %d %s, want its two pages", answer.Code, answer.Body)
	}
	checkAskedVault(t, spaces, "Chemistry")

	if code := postAPI(t, documents, "GetDocument", "", `{"path":"tiny.pdf"}`).Code; code != http.StatusNotFound {
		t.Errorf("GetDocument without a vault answered %d, want 404 for a file the shown vault does not have", code)
	}
	checkAskedVault(t, spaces, "")
}

func TestPageServerDrawsThePageOfTheVaultTheRequestNames(t *testing.T) {
	spaces := newTwoVaults(t)
	mux := http.NewServeMux()
	mux.Handle("GET /"+pagesPattern, NewPageServer(newReader(t, spaces), func(string, error) {}))
	for vault, want := range map[domain.VaultID]int{"Chemistry": http.StatusOK, "": http.StatusNotFound} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pages/0?path=tiny.pdf&wide=400", nil)
		if vault != "" {
			req.Header.Set("Numen-Vault", string(vault))
		}
		page := httptest.NewRecorder()

		mux.ServeHTTP(page, req)

		if page.Code != want {
			t.Errorf("the page of the vault %q answered %d %q, want %d", vault, page.Code, page.Header().Get("Content-Type"), want)
		}
		checkAskedVault(t, spaces, vault)
	}
}
