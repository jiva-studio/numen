package compute

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
)

const (
	// searchPath is the search endpoint of Perplexity, which the server passes on as it is.
	searchPath = "/v1/search"
	// contextPath is the page reading endpoint of Perplexity, which the server passes on as it is.
	contextPath = "/v1/context"
)

var (
	// errInvalidSearch means the server answered something that is not a list of search results.
	errInvalidSearch = errors.New("the Compute server answered no search results")
	// errInvalidPage means the server answered something that is not the page asked for.
	errInvalidPage = errors.New("the Compute server answered no page")
	// errAnswerTooLarge means the server answered more than maxResponseBytes.
	errAnswerTooLarge = errors.New("the Compute server answered more than 64 MiB")
)

type searchBody struct {
	Query            []string `json:"query"`
	MaxResults       int      `json:"max_results"`
	SearchType       string   `json:"search_type"`
	MaxTokensPerPage int      `json:"max_tokens_per_page"`
}

type searchAnswer struct {
	Results *[]struct {
		Title       string `json:"title"`
		URL         string `json:"url"`
		Snippet     string `json:"snippet"`
		Date        string `json:"date"`
		LastUpdated string `json:"last_updated"`
	} `json:"results"`
}

type contextBody struct {
	URLs []string `json:"urls"`
}

type contextAnswer struct {
	Results []struct {
		URL      string `json:"url"`
		Markdown string `json:"markdown"`
		Metadata struct {
			Title string `json:"title"`
		} `json:"metadata"`
		Status struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"status"`
	} `json:"results"`
}

// SearchWeb sends the search to /v1/search of the server at address with the session of token and returns the results
// in the order of the server. Its errors are those of EmbedTexts.
func (s *Server) SearchWeb(ctx context.Context, address, token string, search web.Search) ([]web.Result, error) {
	data, err := s.sendJSON(ctx, address, searchPath, token, searchBody{
		Query: search.Queries, MaxResults: search.MaxResults, SearchType: search.Mode, MaxTokensPerPage: search.MaxTokensPerPage,
	})
	if err != nil {
		return nil, err
	}
	var answer searchAnswer
	if json.Unmarshal(data, &answer) != nil || answer.Results == nil {
		return nil, errInvalidSearch
	}
	results := make([]web.Result, 0, len(*answer.Results))
	for _, one := range *answer.Results {
		results = append(results, web.Result{
			Title: one.Title, URL: one.URL, Snippet: one.Snippet, Date: one.Date, LastUpdated: one.LastUpdated,
		})
	}
	return results, nil
}

// FetchPage asks /v1/context of the server at address with the session of token for the page at pageURL as markdown.
// A page the server could not read is web.PageUnreadError; the other errors are those of EmbedTexts.
func (s *Server) FetchPage(ctx context.Context, address, token, pageURL string) (web.Page, error) {
	data, err := s.sendJSON(ctx, address, contextPath, token, contextBody{URLs: []string{pageURL}})
	if err != nil {
		return web.Page{}, err
	}
	var answer contextAnswer
	if json.Unmarshal(data, &answer) != nil || len(answer.Results) != 1 {
		return web.Page{}, errInvalidPage
	}
	read := answer.Results[0]
	if read.Status.Type != "ok" && read.Status.Type != "not_modified" {
		reason := read.Status.Type
		if read.Status.Message != "" {
			reason += ": " + cutText(read.Status.Message, maxDescribedBytes)
		}
		return web.Page{}, web.PageUnreadError{URL: pageURL, Reason: reason}
	}
	source := read.URL
	if source == "" {
		source = pageURL
	}
	return web.Page{URL: source, Title: read.Metadata.Title, Text: read.Markdown}, nil
}

func (s *Server) sendJSON(ctx context.Context, address, path, token string, body any) ([]byte, error) {
	destination, err := getEndpointAt(address, path)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(body)
	// gomutants:disable-next-line BRANCH_IF reason="the bodies hold only strings, numbers and lists of strings, which json.Marshal never fails on"
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, destination, bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := s.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	defer closeBody(response.Body)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, readStatus(response)
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	if len(data) > maxResponseBytes {
		return nil, errAnswerTooLarge
	}
	return data, nil
}
