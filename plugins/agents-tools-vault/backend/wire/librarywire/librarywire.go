// Package librarywire calls the library use case with the messages of the library tools.
package librarywire

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/textplace"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/library"
)

func SearchLibrary(ctx context.Context, u *library.UseCase, in api.LibrarySearchInput) (api.LibrarySearchOutput, error) {
	call := tools.GetCallContext(ctx)
	matches, err := u.Search(ctx, library.Query{
		Query: in.Query, Limit: in.Limit, Kinds: in.Kinds, Folder: in.Folder,
		CurrentChatID: call["app/chatId"], RunID: call["app/run"], IncludeCurrentChat: in.IncludeCurrentChat,
	})
	if err != nil {
		return api.LibrarySearchOutput{}, err
	}
	out := api.LibrarySearchOutput{Query: in.Query, Matches: make([]api.LibraryMatch, 0, len(matches))}
	for _, match := range matches {
		out.Matches = append(out.Matches, writeMatch(match))
	}
	return out, nil
}

func writeMatch(match library.Match) api.LibraryMatch {
	if target := match.Collection; target != nil {
		return api.LibraryMatch{Kind: "chat", ChatID: target.SourceID, MessageID: target.Selector,
			Author: target.Author, Date: target.At, Title: match.Title, Text: match.Text, URI: match.URI,
			Path: "", Place: nil, Start: nil, Length: nil, Line: nil}
	}
	file := match.File
	return api.LibraryMatch{Path: file.Path, Title: match.Title, Place: newPlace(file.Place), Text: match.Text,
		Start: &file.Start, Length: &file.Length, Line: &file.Line, URI: match.URI,
		Kind: "", ChatID: "", MessageID: "", Author: "", Date: ""}
}

func ReadLibrary(ctx context.Context, u *library.UseCase, in api.LibraryReadInput) (api.LibraryReadOutput, error) {
	read, err := u.Read(ctx, library.ReadRequest{Path: in.Path, Page: in.Page, Start: in.Start, Length: in.Length})
	if err != nil {
		return api.LibraryReadOutput{}, err
	}
	var ranges []api.LibraryRange
	for _, one := range read.Ranges {
		ranges = append(ranges, api.LibraryRange{Start: one.Start, Length: one.Length, Place: newPlace(one.Place)})
	}
	return api.LibraryReadOutput{
		Path: read.Path, Kind: read.Kind, Version: read.Version, Text: read.Text, Start: read.Start,
		Length: len(read.Text), Size: read.Size, NextStart: read.NextStart, Ranges: ranges,
	}, nil
}

func newPlace(place *textplace.Place) *api.Place {
	if place == nil {
		return nil
	}
	return &api.Place{
		Page: place.Page, PageCount: 0, PositionSeconds: place.PositionSeconds, EndSeconds: place.EndSeconds,
		CFI: place.CFI, Chapter: place.Chapter,
	}
}
