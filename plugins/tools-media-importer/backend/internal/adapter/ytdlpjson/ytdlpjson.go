// Package ytdlpjson reads the JSON the yt-dlp program prints and writes about a video: its
// information and its captions.
package ytdlpjson

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/ytdlp"
)

// Output reads what yt-dlp prints.
type Output struct{}

// ParseInfo reads the information yt-dlp prints for a video as JSON. The keys are yt-dlp's own
// (snake_case), so they are read by name from the document and not through struct tags.
func (Output) ParseInfo(raw []byte) (ytdlp.Info, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ytdlp.Info{}, err
	}
	var metadata struct {
		title, language              string
		duration                     float64
		filesize, approximate        int64
		subtitles, automaticCaptions map[string][]struct{}
	}
	for key, target := range map[string]any{
		"title": &metadata.title, "language": &metadata.language, "duration": &metadata.duration,
		"filesize": &metadata.filesize, "filesize_approx": &metadata.approximate,
		"subtitles": &metadata.subtitles, "automatic_captions": &metadata.automaticCaptions,
	} {
		value, ok := fields[key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(value, target); err != nil {
			return ytdlp.Info{}, fmt.Errorf("read %s: %w", key, err)
		}
	}
	return ytdlp.Info{
		Title:       strings.TrimSpace(metadata.title),
		Language:    metadata.language,
		Length:      int(metadata.duration * 1000),
		Bytes:       max(metadata.filesize, metadata.approximate),
		Captions:    getLanguages(metadata.subtitles),
		IsAutomatic: getLanguages(metadata.automaticCaptions),
	}, nil
}

func getLanguages(tracks map[string][]struct{}) []string {
	out := make([]string, 0, len(tracks))
	for language := range tracks {
		out = append(out, language)
	}
	sort.Strings(out)
	return out
}

type videoCaptions struct {
	Events []struct {
		Start    int `json:"tStartMs"`
		Duration int `json:"dDurationMs"`
		Appended int `json:"aAppend"`
		Segments []struct {
			Text string `json:"utf8"`
		} `json:"segs"`
	} `json:"events"`
}

// ParseCues reads the captions yt-dlp writes as JSON into cues in order, none overlapping.
func (Output) ParseCues(raw []byte) ([]ytdlp.Cue, error) {
	var captions videoCaptions
	if err := json.Unmarshal(raw, &captions); err != nil {
		return nil, fmt.Errorf("read captions: %w", err)
	}
	cues := make([]ytdlp.Cue, 0, len(captions.Events))
	for _, event := range captions.Events {
		if event.Appended != 0 {
			continue
		}
		textBuilder := &strings.Builder{}
		for _, segment := range event.Segments {
			textBuilder.WriteString(segment.Text)
		}
		text := strings.Join(strings.Fields(textBuilder.String()), " ")
		if text == "" {
			continue
		}
		cues = append(cues, ytdlp.Cue{
			Text: text,
			From: event.Start,
			To:   event.Start + event.Duration,
		})
	}
	return ytdlp.TrimOverlaps(cues), nil
}
