package hostendpoint

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestSearchTextOfUnknownKindReturnsInvalidArgument(t *testing.T) {
	search := &recordingSearch{}
	client := newTextSearchClient(t, newSearchCallers(search), "token-a")

	_, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "heron", Kinds: []string{"note", "book"},
	}))

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeInvalidArgument {
		t.Fatalf("the kind book returned %v, want invalid argument", err)
	}
	want := `invalid source kind "book": use "note" or "file"`
	if failure.Message() != want {
		t.Errorf("the kind book returned %q, want %q", failure.Message(), want)
	}
	if len(search.textQueries) != 0 {
		t.Errorf("the search ran for a rejected kind: %+v", search.textQueries)
	}
}

func TestSearchTextPassesTheLimitToTheSearchUnchanged(t *testing.T) {
	search := &recordingSearch{}
	client := newTextSearchClient(t, newSearchCallers(search), "token-a")

	for _, limit := range []int32{500, 0} {
		if _, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
			Query: "heron", Limit: limit,
		})); err != nil {
			t.Fatal(err)
		}
	}

	if len(search.textQueries) != 2 || search.textQueries[0].Limit != 500 || search.textQueries[1].Limit != 0 {
		t.Errorf("the search received %+v, want the limits 500 and 0 as given", search.textQueries)
	}
}

func TestChatSearchRequiresAnExplicitScopeForEarlierMessages(t *testing.T) {
	for _, request := range []*v1.SearchTextRequest{
		{Kinds: []string{"chat"}, IncludeCurrentChat: true},
		{Kinds: []string{"chat", "file"}, IncludeCurrentChat: true, CurrentChatId: "chat", RunId: "run"},
		{Kinds: []string{"chat"}, PathPrefix: "notes/"},
	} {
		if _, err := readSearchResultQuery(request); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("scope %v: %v", request, err)
		}
	}
	query, err := readSearchResultQuery(&v1.SearchTextRequest{
		Kinds: []string{"chat"}, CurrentChatId: "chat", RunId: "run", IncludeCurrentChat: true,
	})
	if err != nil || !query.ChatScope.IsEarlier || query.ChatScope.CurrentID != "chat" || query.ChatScope.RunID != "run" {
		t.Fatalf("earlier messages: %+v, %v", query, err)
	}
}
