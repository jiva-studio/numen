package plugins

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	importerPlugin = "tools-media-importer"
	compostPage    = `<!doctype html><html lang="en"><head><title>Compost through the winter</title></head><body>
<nav><a href="/">Home</a></nav>
<article><h1>Compost through the winter</h1>
<p>A heap of leaves and kitchen scraps stays warm through the winter when it is large enough, about a meter on each side. The
heat comes from the bacteria that break the scraps down, and a lid of straw keeps it in.</p>
<p>Turn the heap with a garden fork every second week. The turning brings air to the middle, where the bacteria use it up
first, and moves the cold edges inside, so the whole heap is done by the time the beds are dug.</p>
<p>In spring the finished compost is dark and crumbles in the hand. Spread a layer as deep as a finger over the beds two
weeks before the first beans are sown, and leave it to the worms to carry it down.</p>
</article></body></html>`
)

func TestLinkNoteWrittenByHandGetsTheTextOfItsPage(t *testing.T) {
	const address = "http://compost.garden.test/winter"
	servePageThroughProxy(t, address, compostPage)
	c := startCore(t, nil, map[string]map[string]any{importerPlugin: {"downloadCaptionsAutomatically": true}})

	c.writeFile(t, "Compost.md", "---\ntype: link\nurl: "+address+"\n---\n")

	type searchResults struct {
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	waitUntil(t, "a search that finds the text of the page", func(ctx context.Context) (searchResults, bool, error) {
		var found searchResults
		question := map[string]any{"query": "bacteria", "mode": "SEARCH_MODE_WORDS"}
		err := c.call(ctx, "numen.v1.SearchService/SearchText", question, &found)
		return found, len(found.Results) > 0 && found.Results[0].Path == "Compost.md", err
	})
}

// servePageThroughProxy makes the core and its plugins reach the web through a server of the test that has one page. The
// importer does not fetch a page of this computer, so the page has a name that is not known here.
func servePageThroughProxy(t *testing.T, address, page string) {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != address {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := io.WriteString(w, page); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
}
