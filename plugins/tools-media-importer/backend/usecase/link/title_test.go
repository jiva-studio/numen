package link

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

func dropAll(t *testing.T, s *stubbedLinks, urls ...string) []string {
	t.Helper()
	paths, failed := s.CreateLinks(t.Context(), "talks", urls)
	s.Close()
	if len(failed) > 0 {
		t.Fatalf("failed = %v", failed)
	}
	return paths
}

func TestPageTitleNamesTheNote(t *testing.T) {
	s := newStubbedLinks(t)
	s.fetcher.meta = fetch.Metadata{Title: "Tidal mills"}

	paths := dropAll(t, s, "https://mills.test/a")

	if want := []string{"talks/Tidal mills.md"}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	if content, _ := s.space.Vault.ReadContent(paths[0]); strings.Contains(content, "title:") {
		t.Errorf("the exact file name was repeated in the note: %q", content)
	}
}

func TestSameTitleGetsSuffixes(t *testing.T) {
	s := newStubbedLinks(t)
	s.fetcher.meta = fetch.Metadata{Title: "Tidal mills"}

	paths := dropAll(t, s, "https://mills.test/a", "https://mills.test/b", "https://mills.test/c")

	want := []string{"talks/Tidal mills.md", "talks/Tidal mills 1.md", "talks/Tidal mills 2.md"}
	if !slices.Equal(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestNoTitleFallsBackToTheAddress(t *testing.T) {
	s := newStubbedLinks(t)
	s.fetcher.meta = fetch.Metadata{Title: "unavailable"}
	s.fetcher.metaErr = errors.New("503")
	name, _, err := domain.CreateFilename("https://mills.test/a")
	if err != nil {
		t.Fatal(err)
	}

	paths := dropAll(t, s, "https://mills.test/a")

	if want := []string{"talks/" + name + domain.NoteExtension}; !slices.Equal(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestInvalidTitleFallsBackToTheAddress(t *testing.T) {
	s := newStubbedLinks(t)
	s.fetcher.meta = fetch.Metadata{Title: "two\nlines"}
	paths := dropAll(t, s, "https://mills.test/a")
	name, _, err := domain.CreateFilename("https://mills.test/a")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"talks/" + name + ".md"}) {
		t.Fatalf("paths = %v, want the address", paths)
	}
	if content, _ := s.space.Vault.ReadContent(paths[0]); strings.Contains(content, "title:") {
		t.Errorf("the note kept the invalid title: %q", content)
	}
}

type occupiedNames struct {
	host.FileWriter
	attempts int
}

func (w *occupiedNames) Create(context.Context, string, []byte) error {
	w.attempts++
	return host.ErrAlreadyExists
}

func TestTitledNotesTryTheNameAndTheFirst999Suffixes(t *testing.T) {
	s := newStubbedLinks(t)
	occupied := &occupiedNames{}
	getVault := s.Notes.getVault
	s.Notes.getVault = func(id domain.VaultID) Vault {
		vault := getVault(id)
		vault.Writer = occupied
		return vault
	}
	_, err := s.createTitledNote(t.Context(), "", "talks", "https://mills.test/a", "Tidal mills")
	if err == nil || occupied.attempts != 1000 {
		t.Errorf("creation took %d attempts and returned %v, want 1000 attempts and an error", occupied.attempts, err)
	}
}

type waitingMetadata struct{ ports.Fetcher }

func (waitingMetadata) GetMetadata(ctx context.Context, _ string) (fetch.Metadata, error) {
	<-ctx.Done()
	return fetch.Metadata{}, ctx.Err()
}

func TestPageTitleStopsAfterFifteenSeconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStubbedLinks(t)
		s.Notes.getFetcher = func() ports.Fetcher { return waitingMetadata{} }
		source := clock.System{}
		start := source.Now()
		title := s.getPageTitle(t.Context(), address.URL("https://mills.test/a"))
		if elapsed := source.Now().Sub(start); title != "" || elapsed != 15*time.Second {
			t.Errorf("title = %q after %s, want no title after 15 seconds", title, elapsed)
		}
	})
}

func TestTitleIsSanitized(t *testing.T) {
	s := newStubbedLinks(t)
	s.fetcher.meta = fetch.Metadata{Title: "Mills: wind/water?"}

	paths := dropAll(t, s, "https://mills.test/a")

	if len(paths) != 1 || strings.Count(paths[0], "/") != 1 {
		t.Fatalf("paths = %v, want one note directly in talks", paths)
	}
	content, _ := s.space.Vault.ReadContent(paths[0])
	if !strings.Contains(content, "Mills: wind/water?") {
		t.Errorf("note = %q, want the page title in its frontmatter", content)
	}
}
