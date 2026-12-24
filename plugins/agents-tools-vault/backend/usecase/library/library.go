// Package library searches and reads the text of the files of a vault: notes, books, PDFs, scans and
// recordings.
package library

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chataddress"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/folder"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/textplace"
)

var errNoLibrary = errors.New("the plugin was given neither text versions nor a search index")

var (
	errChatFolder  = errors.New("chat search cannot be combined with a folder")
	errCurrentChat = errors.New("searching earlier turns requires an active chat and run")
	errInvalidChat = errors.New("invalid chat search result")
)

// Query is what a library search looks for.
type Query struct {
	CurrentChatID      string
	RunID              string
	IncludeCurrentChat bool
	Query              string
	Limit              int
	Kinds              []string
	Folder             string
}

// Place is a place in a source: a page of a PDF, a position or range in a recording, or a position in
// an EPUB.
type Place struct {
	Page            int
	PositionSeconds *float64
	EndSeconds      *float64
	CFI             string
	Chapter         string
}

// Match is a passage that matches a library search.
type Match struct {
	ChatID    string
	MessageID string
	Author    string
	Date      string
	Path      string
	Title     string
	Place     *Place
	Text      string
	Start     int
	Length    int
	Line      int
	URI       string
}

// UseCase works the text index and the text versions of one vault. The ports of the library are nil
// when the plugin was given none, and its methods return an error.
type UseCase struct {
	files    ports.FileReader
	notes    ports.NoteLookup
	versions ports.VersionLister
	texts    ports.TextReader
	search   ports.TextSearch
}

// New creates a UseCase over the files and notes of one vault and its library.
func New(files ports.FileReader, notes ports.NoteLookup, versions ports.VersionLister, texts ports.TextReader, search ports.TextSearch) *UseCase {
	return &UseCase{files: files, notes: notes, versions: versions, texts: texts, search: search}
}

// Search returns the passages of the vault index that match the query, best first.
func (u *UseCase) Search(ctx context.Context, in Query) ([]Match, error) {
	query, err := getSearchQuery(in)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Query) == "" {
		return []Match{}, nil
	}
	if u.search == nil {
		return nil, errNoLibrary
	}
	found, err := u.search.SearchText(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("search the library: %w", err)
	}
	titles, err := u.getTitles(ctx, found)
	if err != nil {
		return nil, err
	}
	return getMatches(found, titles)
}

func getSearchQuery(in Query) (host.SearchResultQuery, error) {
	query := host.SearchResultQuery{
		Query: in.Query, Limit: in.Limit, PathPrefix: folder.GetPrefix(in.Folder),
		Kinds: make([]domain.SourceKind, 0, len(in.Kinds)),
	}
	hasChat := slices.Contains(in.Kinds, "chat") || in.IncludeCurrentChat
	if hasChat && in.Folder != "" {
		return host.SearchResultQuery{}, errChatFolder
	}
	for _, kind := range in.Kinds {
		query.Kinds = append(query.Kinds, domain.SourceKind(kind))
	}
	return applyChatScope(query, in)
}

func applyChatScope(query host.SearchResultQuery, in Query) (host.SearchResultQuery, error) {
	if in.IncludeCurrentChat {
		if in.CurrentChatID == "" || in.RunID == "" || len(in.Kinds) > 0 && !slices.Equal(in.Kinds, []string{"chat"}) {
			return host.SearchResultQuery{}, errCurrentChat
		}
		query.Kinds = []domain.SourceKind{"chat"}
	}
	if len(query.Kinds) == 0 {
		query.Kinds = []domain.SourceKind{domain.KindNote, domain.KindFile}
		if in.Folder == "" {
			query.Kinds = append(query.Kinds, "chat")
		}
	}
	if slices.Contains(query.Kinds, "chat") {
		query.CurrentChatID = in.CurrentChatID
		query.RunID = in.RunID
		query.IncludeCurrentChat = in.IncludeCurrentChat
	}
	return query, nil
}

func getMatches(found []host.SearchResult, titles map[string]string) ([]Match, error) {
	matches := make([]Match, 0, len(found))
	for _, result := range found {
		if result.Collection != nil {
			match, err := getChatMatch(result)
			if err != nil {
				return nil, err
			}
			matches = append(matches, match)
			continue
		}
		matches = append(matches, getFileMatch(result, titles[result.Path]))
	}
	return matches, nil
}

func getChatMatch(result host.SearchResult) (Match, error) {
	target := result.Collection
	if target.PluginID != "md.numen.agents.chat.history" || target.Collection != "chats" || result.Path != "" {
		return Match{}, errInvalidChat
	}
	uri, err := chataddress.Format(target.SourceID, target.Selector)
	if err != nil {
		return Match{}, errInvalidChat
	}
	return Match{ChatID: target.SourceID, MessageID: target.Selector, Title: result.Title,
		Author: target.Author, Date: target.At, Text: result.Text, URI: uri,
		Path: "", Place: nil, Start: 0, Length: 0, Line: 0}, nil
}

func getFileMatch(result host.SearchResult, title string) Match {
	place := newPlace(textplace.GetSelector(result.Selector))
	if place != nil && place.CFI != "" {
		place.Chapter = result.PlaceLabel
	}
	return Match{Path: result.Path, Title: title, Place: place, Text: result.Text,
		Start: result.Start, Length: result.Length, Line: result.MatchLine + 1,
		URI:    textplace.FormatAddress(result.Path, result.Start, result.Length),
		ChatID: "", MessageID: "", Author: "", Date: ""}
}

func (u *UseCase) getTitles(ctx context.Context, found []host.SearchResult) (map[string]string, error) {
	titles := make(map[string]string, len(found))
	var notePaths []string
	for _, result := range found {
		if result.Collection != nil {
			continue
		}
		base := path.Base(result.Path)
		titles[result.Path] = strings.TrimSuffix(base, path.Ext(base))
		if strings.HasSuffix(result.Path, domain.NoteExtension) {
			notePaths = append(notePaths, result.Path)
		}
	}
	if len(notePaths) == 0 {
		return titles, nil
	}
	refs, err := u.notes.GetNotes(ctx, notePaths)
	if err != nil {
		return nil, fmt.Errorf("read the titles of the notes: %w", err)
	}
	for notePath, ref := range refs {
		if ref.Title != "" {
			titles[notePath] = ref.Title
		}
	}
	return titles, nil
}

func newPlace(s textplace.Selector) *Place {
	if s.IsEmpty() {
		return nil
	}
	place := &Place{Page: s.Page, PositionSeconds: nil, EndSeconds: nil, CFI: s.CFI, Chapter: ""}
	if len(s.T) > 0 {
		place.PositionSeconds = &s.T[0]
	}
	if len(s.T) > 1 {
		place.EndSeconds = &s.T[1]
	}
	return place
}
