package hostendpoint

import (
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestHostSearchTextPassesTheLimitAndTheResultsPerSource(t *testing.T) {
	for _, limit := range []int32{300, 0} {
		search := &recordingSearch{}
		client := newTextSearchClient(t, newSearchCallers(search), "token-a")

		_, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
			Query: "heron reed", Limit: limit, ResultsPerSource: 10,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if len(search.textQueries) != 1 {
			t.Fatalf("the search ran %d times", len(search.textQueries))
		}
		got := search.textQueries[0]
		if got.Query != "heron reed" || got.Limit != int(limit) || got.ResultsPerSource != 10 {
			t.Errorf("the search received %+v, want the query, the limit %d and 10 per file", got, limit)
		}
	}
}
