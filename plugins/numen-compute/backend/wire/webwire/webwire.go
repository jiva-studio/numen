// Package webwire binds the agent tools web_search and web_fetch to the search of the web of the Compute server.
package webwire

import (
	"context"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/websearch"
)

// The instruction sentences of web_search and web_fetch.
const (
	webSearchUseSentence = "Use web_search for facts the notes do not contain, or that may have changed recently."
	webSearchFewSentence = "Keep to a few web_search calls for one task."
	webFetchUseSentence  = "Use web_fetch on a page only when the snippets of web_search are not enough."
	webSourcesSentence   = "A note written from the web ends with a section Sources that lists the URL of each page used."
)

// Add adds web_search and web_fetch over searcher to registry, offered while isOffered reports true.
func Add(registry *tools.Registry, searcher *websearch.Web, isOffered func(ctx context.Context) bool) error {
	batchSentence := fmt.Sprintf(
		"Put up to %d queries in one web_search call and never call web_search in parallel: each call is billed.", web.MaxQueries,
	)
	err := tools.Add(registry, tools.Spec{
		Name:  "web_search",
		Title: "Search the web with Numen Compute",
		Description: fmt.Sprintf("Search the web on the Numen Compute server with 1 to %d queries at once, and return up to %d "+
			"results: for each its number, title, URL, date where known and a part of its text.", web.MaxQueries, web.ResultsPerSearch),
		Effect:       tools.ReadOnly,
		Instructions: []string{webSearchUseSentence, batchSentence, webSearchFewSentence, webSourcesSentence},
		IsOffered:    isOffered,
	}, func(ctx context.Context, in api.WebSearchInput) (api.WebSearchOutput, error) {
		results, err := searcher.Search(ctx, in.Queries)
		if err != nil {
			return api.WebSearchOutput{}, err
		}
		return writeResults(results), nil
	})
	// gomutants:disable-next-line BRANCH_IF reason="the tool spec is constant and valid, so the first tool is always added and the branch never runs"
	if err != nil {
		return err
	}
	return tools.Add(registry, tools.Spec{
		Name:  "web_fetch",
		Title: "Read a web page with Numen Compute",
		Description: fmt.Sprintf("Read one page of the web on the Numen Compute server and return its title, URL and text as "+
			"markdown. A text longer than %d characters is cut and ends with %s.", web.MaxPageRunes, web.TruncatedMark),
		Effect:       tools.ReadOnly,
		Instructions: []string{webFetchUseSentence, webSourcesSentence},
		IsOffered:    isOffered,
	}, func(ctx context.Context, in api.WebFetchInput) (api.WebFetchOutput, error) {
		page, err := searcher.Fetch(ctx, in.URL)
		if err != nil {
			return api.WebFetchOutput{}, err
		}
		return api.WebFetchOutput{Title: page.Title, URL: page.URL, Text: page.Text}, nil
	})
}

func writeResults(results []web.Result) api.WebSearchOutput {
	out := api.WebSearchOutput{Results: make([]api.WebSearchResult, 0, len(results))}
	for i, result := range results {
		date := result.Date
		if date == "" {
			date = result.LastUpdated
		}
		out.Results = append(out.Results, api.WebSearchResult{
			Number: i + 1, Title: result.Title, URL: result.URL, Date: date, Snippet: strings.TrimSpace(result.Snippet),
		})
	}
	return out
}
