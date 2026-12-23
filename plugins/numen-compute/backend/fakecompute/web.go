package fakecompute

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
)

const (
	// SearchPath is the search endpoint of Perplexity the fake answers, relative to URL.
	SearchPath = "/v1/search"
	// ContextPath is the page reading endpoint of Perplexity the fake answers, relative to URL.
	ContextPath = "/v1/context"
	// PageCost is what the fake names as the cost of each page it reads, in US dollars.
	PageCost = 0.001
	// urlKey is the key of the address of a page in the answers of Perplexity.
	urlKey = "url"
)

// SearchResult is one item of the results of /v1/search, answered under the JSON keys of Perplexity.
type SearchResult struct {
	Title       string
	URL         string
	Snippet     string
	Date        string
	LastUpdated string
}

// Page is a page of the web the fake reads: its address, its title and its markdown.
type Page struct {
	URL      string
	Title    string
	Markdown string
}

// SearchRequest is a request of the search endpoint: its fields, with a query of one string as a list of one, and, in
// Body, the bytes it came as.
type SearchRequest struct {
	Query            []string
	MaxResults       int
	SearchType       string
	MaxTokensPerPage int
	Body             []byte
}

type searchBody struct {
	Query            json.RawMessage `json:"query"`
	MaxResults       int             `json:"max_results"`
	SearchType       string          `json:"search_type"`
	MaxTokensPerPage int             `json:"max_tokens_per_page"`
}

// ContextRequest is a request of the page reading endpoint: the addresses it names and, in Body, the bytes it came as.
type ContextRequest struct {
	URLs []string `json:"urls"`
	Body []byte   `json:"-"`
}

// SetSearchResults sets the results the fake answers every search with; until it is called a search finds nothing.
func (s *Server) SetSearchResults(results ...SearchResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searchResults = slices.Clone(results)
}

// SetPages sets the pages the fake reads. An address it holds no page of is answered with the status crawl_failed.
func (s *Server) SetPages(pages ...Page) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages = make(map[string]Page, len(pages))
	for _, page := range pages {
		s.pages[page.URL] = page
	}
}

// SetWebFailure makes the fake answer every search and page reading with the status and a body without a code, as a
// refusal of Perplexity the Compute server passes on; 0 answers them again.
func (s *Server) SetWebFailure(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.webFailure = status
}

// ListSearchRequests returns the searches that carried the accepted bearer, in order.
func (s *Server) ListSearchRequests() []SearchRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.searches)
}

// ListContextRequests returns the page readings that carried the accepted bearer, in order.
func (s *Server) ListContextRequests() []ContextRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.contexts)
}

func (s *Server) serveSearch(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, isTaken := s.takeWebRequest(w, r)
	if !isTaken {
		return
	}
	request, err := readSearch(body)
	if err != nil || len(request.Query) == 0 || len(request.Query) > 5 {
		writeError(w, http.StatusBadRequest, "the query must be a string or 1 to 5 strings")
		return
	}
	s.searches = append(s.searches, request)
	if !s.countWebRequest(w) {
		return
	}
	results := make([]map[string]any, 0, len(s.searchResults))
	for _, one := range s.searchResults {
		if request.MaxResults > 0 && len(results) == request.MaxResults {
			break
		}
		results = append(results, map[string]any{
			"title": one.Title, urlKey: one.URL, "snippet": one.Snippet, "date": one.Date, "last_updated": one.LastUpdated,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": "search-1", "results": results})
}

func readSearch(body []byte) (SearchRequest, error) {
	var sent searchBody
	if err := json.Unmarshal(body, &sent); err != nil {
		return SearchRequest{}, err
	}
	request := SearchRequest{Query: nil, MaxResults: sent.MaxResults, SearchType: sent.SearchType, MaxTokensPerPage: sent.MaxTokensPerPage, Body: body}
	var one string
	if json.Unmarshal(sent.Query, &one) == nil {
		request.Query = []string{one}
		return request, nil
	}
	err := json.Unmarshal(sent.Query, &request.Query)
	return request, err
}

func (s *Server) serveContext(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	body, isTaken := s.takeWebRequest(w, r)
	if !isTaken {
		return
	}
	var request ContextRequest
	if json.Unmarshal(body, &request) != nil || len(request.URLs) == 0 {
		writeError(w, http.StatusBadRequest, "the urls are missing")
		return
	}
	request.Body = body
	s.contexts = append(s.contexts, request)
	if !s.countWebRequest(w) {
		return
	}
	results := make([]map[string]any, 0, len(request.URLs))
	fetched := 0
	for _, address := range request.URLs {
		page, isKnown := s.pages[address]
		if !isKnown {
			results = append(results, map[string]any{urlKey: address, "status": getStatus("crawl_failed")})
			continue
		}
		fetched++
		results = append(results, map[string]any{
			urlKey: address, "markdown": page.Markdown, "status": getStatus("ok"),
			"metadata": map[string]any{"source_url": address, "title": page.Title},
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"request_id": "context-1", "results": results,
		"usage": map[string]any{"fetched_urls": fetched, "cost": map[string]any{"currency": "USD", "total_cost": PageCost * float64(fetched)}},
	})
}

func (s *Server) takeWebRequest(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		writeError(w, http.StatusUnauthorized, "no live session")
		return nil, false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "the body could not be read")
		return nil, false
	}
	return body, true
}

func (s *Server) countWebRequest(w http.ResponseWriter) bool {
	if s.webFailure != 0 {
		writeJSON(w, s.webFailure, map[string]any{errorField: map[string]any{"message": http.StatusText(s.webFailure)}})
		return false
	}
	if s.used >= s.limit {
		writeLimit(w, s.limitCode)
		return false
	}
	s.used++
	return true
}

func getStatus(kind string) map[string]any {
	return map[string]any{"type": kind}
}
