// Package recordjson writes and reads the file the plugin keeps for each saved search.
package recordjson

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
)

type place struct {
	Page            int      `json:"page,omitempty"`
	PositionSeconds *float64 `json:"positionSeconds,omitempty"`
	EndSeconds      *float64 `json:"endSeconds,omitempty"`
	CFI             string   `json:"cfi,omitempty"`
	Chapter         string   `json:"chapter,omitempty"`
}

type result struct {
	Path        string   `json:"path"`
	Title       string   `json:"title"`
	Kind        string   `json:"kind"`
	Place       *place   `json:"place,omitempty"`
	Text        string   `json:"text,omitempty"`
	Start       int      `json:"start"`
	Length      int      `json:"length"`
	Line        int      `json:"line"`
	URI         string   `json:"uri"`
	Score       *float64 `json:"score,omitempty"`
	IsWholeFile bool     `json:"isWholeFile,omitempty"`
}

type problem struct {
	Line       int               `json:"line"`
	Column     int               `json:"column"`
	EndLine    int               `json:"endLine,omitempty"`
	EndColumn  int               `json:"endColumn,omitempty"`
	Message    string            `json:"message"`
	Params     map[string]string `json:"params,omitempty"`
	Suggestion string            `json:"suggestion,omitempty"`
}

type warning struct {
	Message string            `json:"message"`
	Params  map[string]string `json:"params,omitempty"`
}

type record struct {
	Path            string            `json:"path"`
	QueryHash       string            `json:"queryHash"`
	Floor           float64           `json:"floor"`
	ComputedAt      time.Time         `json:"computedAt"`
	StaleSince      *time.Time        `json:"staleSince,omitempty"`
	FailedAt        *time.Time        `json:"failedAt,omitempty"`
	Failure         string            `json:"failure,omitempty"`
	Order           resultcache.Order `json:"order"`
	Reranker        string            `json:"reranker,omitempty"`
	IndexGeneration string            `json:"indexGeneration,omitempty"`
	Results         []result          `json:"results"`
	Warnings        []warning         `json:"warnings"`
	Errors          []problem         `json:"errors"`
}

// Codec is the JSON form of the record of a saved search.
type Codec struct{}

// Encode returns the bytes of the record.
func (Codec) Encode(from resultcache.Record) ([]byte, error) {
	return json.Marshal(buildRecord(from))
}

// Decode reads a record. It returns false for bytes that are not a record: broken JSON, a value that is
// not an object, a field of another kind or a field a record does not have.
func (Codec) Decode(raw []byte) (resultcache.Record, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return resultcache.Record{}, false
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var stored record
	if err := decoder.Decode(&stored); err != nil {
		return resultcache.Record{}, false
	}
	return buildDomain(stored), true
}

func buildRecord(from resultcache.Record) record {
	results := convert(from.Results, buildResult)
	problems := convert(from.Errors, func(one resultcache.Problem) problem { return problem(one) })
	warnings := convert(from.Warnings, func(one resultcache.Warning) warning { return warning(one) })
	return record{
		Path: from.Path, QueryHash: from.QueryHash, Floor: from.Floor, ComputedAt: from.ComputedAt,
		StaleSince: from.StaleSince, FailedAt: from.FailedAt, Failure: from.Failure, Order: from.Order,
		Reranker: from.Reranker, IndexGeneration: from.IndexGeneration,
		Results: results, Warnings: warnings, Errors: problems,
	}
}

func buildResult(from resultcache.Result) result {
	out := result{
		Path: from.Path, Title: from.Title, Kind: from.Kind, Place: nil, Text: from.Text, Start: from.Start,
		Length: from.Length, Line: from.Line, URI: from.URI, Score: from.Score, IsWholeFile: from.IsWholeFile,
	}
	if from.Place != nil {
		moved := place(*from.Place)
		out.Place = &moved
	}
	return out
}

func buildDomain(from record) resultcache.Record {
	results := convert(from.Results, buildDomainResult)
	problems := convert(from.Errors, func(one problem) resultcache.Problem { return resultcache.Problem(one) })
	warnings := convert(from.Warnings, func(one warning) resultcache.Warning { return resultcache.Warning(one) })
	return resultcache.Record{
		Path: from.Path, QueryHash: from.QueryHash, Floor: from.Floor, ComputedAt: from.ComputedAt,
		StaleSince: from.StaleSince, FailedAt: from.FailedAt, Failure: from.Failure, Order: from.Order,
		Reranker: from.Reranker, IndexGeneration: from.IndexGeneration,
		Results: results, Warnings: warnings, Errors: problems,
	}
}

func buildDomainResult(from result) resultcache.Result {
	out := resultcache.Result{
		Path: from.Path, Title: from.Title, Kind: from.Kind, Place: nil, Text: from.Text, Start: from.Start,
		Length: from.Length, Line: from.Line, URI: from.URI, Score: from.Score, IsWholeFile: from.IsWholeFile,
	}
	if from.Place != nil {
		moved := resultcache.Place(*from.Place)
		out.Place = &moved
	}
	return out
}

func convert[From, To any](list []From, build func(From) To) []To {
	if list == nil {
		return nil
	}
	out := make([]To, len(list))
	for i, one := range list {
		out[i] = build(one)
	}
	return out
}
