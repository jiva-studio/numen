package recognition

import (
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
)

func getTextSegments(format RecordFormat, rec *progress.Record, index int) ([]domain.TextSegment, error) {
	out := make([]domain.TextSegment, 0, len(rec.Pages[index]))
	for _, one := range rec.Pages[index] {
		selector, err := format.EncodeSelector(index, one.Rects)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.TextSegment{Text: one.Text, Heading: one.Section, Selector: selector, LineConfidence: one.LineConfidence})
	}
	return out, nil
}

func getText(format RecordFormat, rec *progress.Record) (domain.VersionText, error) {
	var segments []domain.TextSegment
	for index := range rec.Pages {
		page, err := getTextSegments(format, rec, index)
		if err != nil {
			return domain.VersionText{}, err
		}
		segments = append(segments, page...)
	}
	return domain.NewVersionText(domain.TextVersion{
		Path: "", PluginID: "", Key: "", Source: "", Kind: progress.TextKind, File: "",
		InputHash: "", TextHash: "", IsPartial: false, CreateTime: time.Time{},
	}, segments), nil
}
