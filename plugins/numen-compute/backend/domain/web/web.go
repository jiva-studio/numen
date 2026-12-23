// Package web is a search of the web and a page read from it, as the Compute server answers them. It is pure: no
// server.
package web

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	// MaxQueries is the most queries one search takes; the server bills them as one request.
	MaxQueries = 5
	// ResultsPerSearch is how many results a search asks for.
	ResultsPerSearch = 5
	// ModeFast is the search mode of the server that answers fastest and costs least.
	ModeFast = "fast"
	// SnippetTokens bounds the snippet of each result, in tokens of the provider.
	SnippetTokens = 256
	// MaxPageRunes bounds the text of a page given to the model.
	MaxPageRunes = 14000
	// TruncatedMark ends a text cut at MaxPageRunes.
	TruncatedMark = "[truncated]"
)

var (
	// ErrNoQuery means a search names no query.
	ErrNoQuery = errors.New("give at least one search query")
	// ErrTooManyQueries means a search names more queries than MaxQueries.
	ErrTooManyQueries = fmt.Errorf("give at most %d search queries in one call", MaxQueries)
	// ErrInvalidPageAddress means the address of a page is not an absolute http or https address.
	ErrInvalidPageAddress = errors.New("the address of the page must be an absolute http or https address")
)

// Search is one billed search of the web: its queries, how many results it asks for, its mode and the bound of each
// snippet.
type Search struct {
	Queries          []string
	MaxResults       int
	Mode             string
	MaxTokensPerPage int
}

// ParseSearch returns the fast search of the queries, trimmed, without the empty ones. It fails with ErrNoQuery or
// ErrTooManyQueries.
func ParseSearch(queries []string) (Search, error) {
	kept := make([]string, 0, len(queries))
	for _, query := range queries {
		if query = strings.TrimSpace(query); query != "" {
			kept = append(kept, query)
		}
	}
	if len(kept) == 0 {
		return Search{}, ErrNoQuery
	}
	if len(kept) > MaxQueries {
		return Search{}, ErrTooManyQueries
	}
	return Search{Queries: kept, MaxResults: ResultsPerSearch, Mode: ModeFast, MaxTokensPerPage: SnippetTokens}, nil
}

// Result is one result of a search. Date and LastUpdated are empty where the server names none.
type Result struct {
	Title       string
	URL         string
	Snippet     string
	Date        string
	LastUpdated string
}

// Page is a page of the web as markdown, with the address it came from and its title.
type Page struct {
	URL   string
	Title string
	Text  string
}

// PageUnreadError means the server could not read the page: Reason is the status it named.
type PageUnreadError struct {
	URL    string
	Reason string
}

func (e PageUnreadError) Error() string {
	return fmt.Sprintf("the page %s could not be read: %s", e.URL, e.Reason)
}

// CheckPageAddress returns the address trimmed, or ErrInvalidPageAddress.
func CheckPageAddress(address string) (string, error) {
	address = strings.TrimSpace(address)
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrInvalidPageAddress
	}
	return address, nil
}

// CutText returns the text, or its first limit runes followed by a line with TruncatedMark.
func CutText(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	end := 0
	for range limit {
		_, size := utf8.DecodeRuneInString(text[end:])
		end += size
	}
	return text[:end] + "\n" + TruncatedMark
}
