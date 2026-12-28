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
