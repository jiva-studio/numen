package contenttype_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestAFileIsShownInlineOnlyWhenItIsAPictureOrAReaderDeclaresATypeNoBrowserRuns(t *testing.T) {
	declared := []domain.ContentType{
		"application/x-scroll", "audio/*", "video/x-reel", "text/plain", "text/html", "application/xhtml+xml", "application/x-javascript", "application/xml",
	}
	for _, c := range []struct {
		mime domain.ContentType
		want bool
	}{
		{"image/png", true},
		{"image/svg+xml", true},
		{"application/x-scroll", true},
		{"audio/x-chant", true},
		{"video/x-reel", true},
		{"video/x-other", false},
		{"application/x-codex", false},
		{"text/plain", false},
		{"text/html", false},
		{"application/xhtml+xml", false},
		{"application/x-javascript", false},
		{"application/xml", false},
		{domain.UnknownContentType, false},
		{"", false},
	} {
		if got := contenttype.IsShownInline(c.mime, declared); got != c.want {
			t.Errorf("IsShownInline(%q) = %v, want %v", c.mime, got, c.want)
		}
	}
	if contenttype.IsShownInline("application/x-scroll", nil) {
		t.Error("a scroll is shown with no reader that declares it")
	}
}

func TestIsMarkupIsTrueForAnXMLType(t *testing.T) {
	for mime, want := range map[domain.ContentType]bool{"image/svg+xml": true, "application/xml": true, "image/png": false, "text/plain": false} {
		if got := contenttype.IsMarkup(mime); got != want {
			t.Errorf("IsMarkup(%q) = %v, want %v", mime, got, want)
		}
	}
}
