package container

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// listDecodedRecordings lists recordings in the formats the transcription plugin decodes.
func listDecodedRecordings() []string {
	return []string{"talks/lecture.mp3", "talks/lecture.wav", "talks/lecture.flac"}
}

// listUndecodedRecordings lists recordings in formats the transcription plugin does not decode.
func listUndecodedRecordings() []string {
	return []string{"talks/lecture.m4a", "talks/lecture.ogg", "talks/lecture.webm", "talks/lecture.mp4", "talks/lecture.mkv", "talks/lecture.mov"}
}

func TestOcrFeedTypes(t *testing.T) {
	checkFeedTypes(t, "md.numen.engines.ocr", []domain.ContentType{pdfType, pngType}, []domain.ContentType{noteType, epubType, mp3Type, mp4Type})
}

func TestTranscriptionFeedTypes(t *testing.T) {
	table := contenttype.Open()
	takes := getContentTypes(table, listDecodedRecordings())
	ignores := append(getContentTypes(table, listUndecodedRecordings()), noteType, pdfType, epubType, pngType)
	checkFeedTypes(t, "md.numen.engines.transcription", takes, ignores)
}

func TestTranscriptionOffersTranscribeOnlyForTheFormatsItDecodes(t *testing.T) {
	table := contenttype.Open()
	condition := getTranscribeCondition(t)
	for _, path := range listDecodedRecordings() {
		values := plugin.NewTargetValues(path, false, table.GetContentType(path)).Get()
		if got := condition.Evaluate(values); got != when.True {
			t.Errorf("Transcribe over %s is %v, want offered", path, got)
		}
	}
	for _, path := range listUndecodedRecordings() {
		values := plugin.NewTargetValues(path, false, table.GetContentType(path)).Get()
		if got := condition.Evaluate(values); got != when.False {
			t.Errorf("Transcribe over %s is %v, want not offered", path, got)
		}
	}
}

func getTranscribeCondition(t *testing.T) when.Condition {
	t.Helper()
	for _, one := range getPluginManifests(t) {
		if one.ID != "md.numen.engines.transcription" {
			continue
		}
		for _, handler := range one.Contributes.Handlers {
			if handler.Title != "Transcribe" {
				continue
			}
			condition, err := when.Parse(handler.When)
			if err != nil {
				t.Fatal(err)
			}
			return condition
		}
	}
	t.Fatal("the transcription plugin declares no Transcribe handler")
	return when.Condition{}
}

func getContentTypes(table contenttype.Table, paths []string) []domain.ContentType {
	types := make([]domain.ContentType, 0, len(paths))
	for _, path := range paths {
		types = append(types, table.GetContentType(path))
	}
	return types
}
