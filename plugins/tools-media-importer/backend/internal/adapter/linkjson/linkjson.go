// Package linkjson writes the JSON of the files the plugin keeps for a link: the record beside its
// text and the selectors of the segments of its text.
package linkjson

import (
	"encoding/json"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/selector"
)

type record struct {
	Address    string          `json:"address"`
	Title      string          `json:"title,omitempty"`
	Producer   string          `json:"producer,omitempty"`
	Downloader string          `json:"downloader,omitempty"`
	Kind       domain.TextKind `json:"kind,omitempty"`
}

type timeSelector struct {
	T []float64 `json:"t,omitempty"`
}

// Codec is the JSON form of the files of a link.
type Codec struct{}

// EncodeRecord returns the record as it is kept.
func (Codec) EncodeRecord(rec linkrecord.Record) ([]byte, error) {
	return json.Marshal(record(rec))
}

// DecodeRecord reads a record as it is kept.
func (Codec) DecodeRecord(raw []byte) (linkrecord.Record, error) {
	var rec record
	err := json.Unmarshal(raw, &rec)
	return linkrecord.Record(rec), err
}

// EncodeTime returns the selector as the host keeps it.
func (Codec) EncodeTime(at selector.Time) (domain.Selector, error) {
	raw, err := json.Marshal(timeSelector(at))
	if err != nil {
		return "", err
	}
	return domain.Selector(raw), nil
}
