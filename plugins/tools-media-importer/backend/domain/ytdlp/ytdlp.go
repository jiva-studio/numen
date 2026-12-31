// Package ytdlp holds what the yt-dlp program tells about a video: its information and its captions.
package ytdlp

import "sort"

// Cue is one stretch of speech: the transcript, and the milliseconds of the recording it spans.
type Cue struct {
	Text string
	From int
	To   int
}

// Info is what yt-dlp reports about a video. Length is in milliseconds.
type Info struct {
	Title       string
	Language    string
	Length      int
	Bytes       int64
	Captions    []string
	IsAutomatic []string
}

// TrimOverlaps puts the cues in order of their start and cuts the end of each at the start of the next.
func TrimOverlaps(cues []Cue) []Cue {
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].From < cues[j].From })
	for i := range cues {
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="Equal endpoints already give the assigned value."
		if i+1 < len(cues) && cues[i].To > cues[i+1].From {
			cues[i].To = cues[i+1].From
		}
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="Equal endpoints already give the assigned value."
		if cues[i].To < cues[i].From {
			cues[i].To = cues[i].From
		}
	}
	return cues
}
