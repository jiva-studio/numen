package search_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type messageReader struct{}

func (messageReader) ReadPluginSource(context.Context, domain.Vault, string, string) (source.PluginText, error) {
	return source.PluginText{Text: "a disorder in the archive"}, nil
}

func TestTextSearchListsANoteOnceAndSeveralMessagesOfAChat(t *testing.T) {
	c := newCorpus(t)
	const note, chat = "notes/Entropy.md", "/plugin/example/chats/archive/"
	var hits []domain.SearchResult
	for i, id := range []string{"1", "2", "3", "4", "5"} {
		hits = append(hits,
			domain.SearchResult{ChunkID: domain.ChunkID("n" + id), Path: note, Kind: domain.KindNote, Start: i * 5, Length: 5},
			domain.SearchResult{ChunkID: domain.ChunkID("m" + id), Path: chat + id, Kind: domain.KindPlugin, Length: 10},
		)
	}
	finds := search.New(fixedWords{found: hits}, vaultreader.Readers{}, nil, nil, search.SourceStatus{}).
		WithPluginReader(func() sourceport.PluginReader { return messageReader{} })
	kindsOfNotes := &kindsOf{}
	find := search.NewFindText(finds, c.db.Notes().Queries(), c.db.Notes().Queries(), kindsOfNotes)
	kinds := []domain.SourceKind{domain.KindNote, domain.KindFile, domain.KindPlugin}

	for _, tc := range []struct{ each, notes, messages int }{
		{each: 0, notes: 1, messages: 3},
		{each: 2, notes: 2, messages: 2},
	} {
		got, err := find.Execute(t.Context(), c.first, "disorder", search.Lexical, search.Parameters{Limit: 8, Each: tc.each, Kinds: kinds})
		if err != nil {
			t.Fatal(err)
		}
		notes, messages := 0, 0
		for _, result := range got.Results {
			if result.Kind == domain.KindPlugin {
				messages++
			} else {
				notes++
			}
		}
		if paths := kindsOfNotes.requests[len(kindsOfNotes.requests)-1]; !slices.Equal(paths, []string{note}) {
			t.Errorf("tab paths = %v, want only %s", paths, note)
		}
		if notes != tc.notes || messages != tc.messages {
			t.Errorf("%d per source found %d passages of the note and %d messages, want %d and %d", tc.each, notes, messages, tc.notes, tc.messages)
		}
	}
}
