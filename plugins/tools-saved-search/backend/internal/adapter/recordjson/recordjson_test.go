package recordjson_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/indexstate"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
)

func newRecord() resultcache.Record {
	computedAt := time.Date(2026, 11, 14, 9, 30, 0, 0, time.UTC)
	staleSince := time.Date(2026, 11, 14, 9, 41, 12, 0, time.UTC)
	failedAt := time.Date(2026, 11, 14, 9, 52, 0, 0, time.UTC)
	page := resultcache.Place{Page: 14}
	score := 0.913
	return resultcache.Record{
		Path:            "Harbor/Harbor master- winter storms.md",
		QueryHash:       resultcache.HashText(`meaning("the harbor master in a winter storm").top(30)`),
		Floor:           0.3,
		ComputedAt:      computedAt,
		StaleSince:      &staleSince,
		FailedAt:        &failedAt,
		Failure:         "the reranking service did not answer",
		Order:           resultcache.OrderReranked,
		Reranker:        "Harbor reranker",
		IndexGeneration: "gen-42",
		Results: []resultcache.Result{{
			Path: "Logbooks/1911.pdf", Title: "1911", Kind: "pdf", Place: &page,
			Text:  "…the harbor master rowed out to the moored boats while the storm…",
			Start: 48210, Length: 2410, Line: 380, URI: "numen:Logbooks%2F1911.pdf?start=48210&length=2410", Score: &score,
		}},
		Warnings: []resultcache.Warning{{Message: "searchQuery.tooManyPassages", Params: map[string]string{"count": "100"}}},
		Errors:   []resultcache.Problem{},
	}
}

func TestDecodeReadsWhatEncodeWrote(t *testing.T) {
	record := newRecord()

	raw, err := recordjson.Codec{}.Encode(record)
	if err != nil {
		t.Fatal(err)
	}
	decoded, ok := recordjson.Codec{}.Decode(raw)

	if !ok {
		t.Fatalf("Decode(%s) is no record", raw)
	}
	if !reflect.DeepEqual(decoded, record) {
		t.Errorf("Decode(Encode(record)) = %+v, want %+v", decoded, record)
	}
}

func TestEncodeWritesTheKeysOfTheRecord(t *testing.T) {
	raw, err := recordjson.Codec{}.Encode(newRecord())
	if err != nil {
		t.Fatal(err)
	}

	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"path", "queryHash", "floor", "computedAt", "staleSince", "failedAt", "failure", "order", "reranker",
		"indexGeneration", "results", "warnings", "errors",
	} {
		if _, isThere := keys[key]; !isThere {
			t.Errorf("record %s has no key %q", raw, key)
		}
	}
	if string(keys["computedAt"]) != `"2026-11-14T09:30:00Z"` || string(keys["failedAt"]) != `"2026-11-14T09:52:00Z"` {
		t.Errorf("computedAt = %s, failedAt = %s, want UTC RFC 3339 with seconds", keys["computedAt"], keys["failedAt"])
	}
}

func TestEncodeOmitsUnsetMarks(t *testing.T) {
	record := newRecord()
	record.StaleSince, record.FailedAt, record.Failure, record.Reranker = nil, nil, "", ""

	raw, err := recordjson.Codec{}.Encode(record)
	if err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{`"staleSince"`, `"failedAt"`, `"failure"`, `"reranker"`} {
		if strings.Contains(string(raw), key) {
			t.Errorf("record %s holds %s, want it absent when not set", raw, key)
		}
	}
}

func TestDecodeOfBrokenBytesIsNoRecord(t *testing.T) {
	for name, raw := range map[string]string{
		"broken JSON":             `{"path": "Harbor/Gale.md", "results": [`,
		"a field of a wrong kind": `{"path": 12, "results": []}`,
		"not an object":           `["Harbor/Gale.md"]`,
		"empty":                   ``,
		"null":                    ` null `,
		"a record of the old shape": `{"path": "Harbor/Gale.md", "rerankHash": "ab", "limit": 20, "results": [], ` +
			`"rerankScores": {}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if record, ok := (recordjson.Codec{}).Decode([]byte(raw)); ok {
				t.Errorf("Decode(%q) = %+v, want no record", raw, record)
			}
		})
	}
}

func TestTheCodecDistinguishesNullFromAnEmptyList(t *testing.T) {
	codec := recordjson.Codec{}
	for _, raw := range []string{`{"results":null}`, `{"results":[]}`} {
		record, ok := codec.Decode([]byte(raw))
		if !ok {
			t.Fatalf("Decode(%s) failed", raw)
		}
		encoded, err := codec.Encode(record)
		if err != nil || !strings.Contains(string(encoded), raw[1:len(raw)-1]) {
			t.Errorf("round trip of %s returned %s, %v", raw, encoded, err)
		}
	}
}

func TestIndexDecodeRejectsEachInvalidField(t *testing.T) {
	for name, raw := range map[string]string{
		"invalid recipe":    `{"feedId":"first","files":{},"seq":1,"recipe":42}`,
		"missing files":     `{"feedId":"first","seq":1}`,
		"missing feed":      `{"files":{},"seq":1}`,
		"negative sequence": `{"feedId":"first","files":{},"seq":-1}`,
	} {
		t.Run(name, func(t *testing.T) {
			if state, ok := (recordjson.IndexCodec{}).Decode([]byte(raw)); ok {
				t.Errorf("Decode(%q) = %+v, want invalid index", raw, state)
			}
		})
	}
}

func TestIndexDecodeAcceptsAnEmptyFeedAtSequenceZero(t *testing.T) {
	state, ok := (recordjson.IndexCodec{}).Decode([]byte(`{"feedId":"first","files":{},"seq":0}`))
	want := indexstate.State{FeedID: "first", Files: map[int64]indexstate.File{}}
	if !ok || !reflect.DeepEqual(state, want) {
		t.Errorf("Decode = (%+v, %v), want (%+v, true)", state, ok, want)
	}
}
