package local_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/pulltest"
)

func TestRead_ReturnsTheListedHashOfAnAbsentFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Files.StatErr["listed.pdf"] = host.ErrFileAbsent
	w.Files.StatErr["unlisted.pdf"] = host.ErrFileAbsent
	w.Files.StatErr["broken.md"] = errors.New("stat boom")
	w.Files.Stats["ok.md"] = domain.FileStat{Path: "ok.md", Hash: "h-ok"}
	w.Absent.Listed = []host.AbsentFile{{Path: "listed.pdf", Hash: "h-listed"}}

	local, err := w.Local.Read(t.Context(), "missing.md")
	h, isListed := local.Hash, local.IsListed
	if err != nil || isListed || h != "" {
		t.Errorf("Read(missing) = (%q, %v, %v)", h, isListed, err)
	}
	local, err = w.Local.Read(t.Context(), "listed.pdf")
	h, isListed = local.Hash, local.IsListed
	if err != nil || !isListed || h != "h-listed" {
		t.Errorf("Read(listed) = (%q, %v, %v)", h, isListed, err)
	}
	if _, err := w.Local.Read(t.Context(), "unlisted.pdf"); !errors.Is(err, host.ErrFileAbsent) {
		t.Errorf("Read(unlisted) err = %v, want ErrFileAbsent", err)
	}
	if _, err := w.Local.Read(t.Context(), "broken.md"); err == nil {
		t.Errorf("Read(broken) = nil, want error")
	}
	local, err = w.Local.Read(t.Context(), "ok.md")
	h, isListed = local.Hash, local.IsListed
	if err != nil || isListed || h != "h-ok" {
		t.Errorf("Read(ok) = (%q, %v, %v)", h, isListed, err)
	}
}

func TestRead_ReturnsTheListedHashAtThePathAListedFileMovedTo(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Files.StatErr["Lecture.mp4"] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: "Lecture.mp4", Hash: "h-lecture"}}
	if _, err := w.Local.Read(t.Context(), "Lecture.mp4"); err != nil {
		t.Fatal(err)
	}
	if err := w.Local.Move(t.Context(), "Lecture.mp4", "Talks/Lecture.mp4", nil); err != nil {
		t.Fatal(err)
	}
	w.Files.StatErr["Talks/Lecture.mp4"] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: "Talks/Lecture.mp4", Hash: "h-lecture"}}

	local, err := w.Local.Read(t.Context(), "Talks/Lecture.mp4")

	if err != nil || !local.IsListed || local.Hash != "h-lecture" {
		t.Errorf("Read(moved) = (%q, %v, %v), want the listed hash", local.Hash, local.IsListed, err)
	}
}

func TestRead_ReturnsTheHashAnEvictedFileIsListedWith(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Files.StatErr["Lecture.mp4"] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: "Lecture.mp4", Hash: "h-lecture"}}
	if _, err := w.Local.Read(t.Context(), "Lecture.mp4"); err != nil {
		t.Fatal(err)
	}
	if err := w.Local.Evict(t.Context(), "Slides.pdf", "h-slides"); err != nil {
		t.Fatal(err)
	}
	w.Files.StatErr["Slides.pdf"] = host.ErrFileAbsent

	local, err := w.Local.Read(t.Context(), "Slides.pdf")

	if err != nil || !local.IsListed || local.Hash != "h-slides" {
		t.Errorf("Read(evicted) = (%q, %v, %v), want the listed hash", local.Hash, local.IsListed, err)
	}
}
