package link

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

func TestReadOfAFileThatIsNoLinkNoteFails(t *testing.T) {
	s := newStubbedLinks(t)
	const linkTo = "---\ntype: link\nurl: "
	for name, one := range map[string]struct {
		path, content string
		want          error
	}{
		"another extension": {"notes/note.txt", linkTo + "https://example.com/\n---\n", ErrNotALink},
		"no url":            {"notes/empty.md", linkTo + "\"\"\n---\n", ErrNotALink},
		"a number as url":   {"notes/number.md", linkTo + "42\n---\n", ErrNotALink},
		"an ftp url":        {"notes/ftp.md", linkTo + "ftp://example.com/file\n---\n", address.ErrNotAURL},
		"another type":      {"notes/deck.md", "---\ntype: deck\nurl: https://example.com/\n---\n", ErrNotALink},
	} {
		s.space.Vault.WriteFile(one.path, one.content)
		if _, err := s.Read(t.Context(), one.path); !errors.Is(err, one.want) || !errors.Is(err, ErrNotALink) {
			t.Errorf("%s: Read = %v, want %v", name, err, one.want)
		} else if errors.Is(one.want, ErrNotALink) && errors.Is(err, address.ErrNotAURL) {
			t.Errorf("%s: expected no address to parse, got %v", name, err)
		}
	}
	if _, err := s.Read(t.Context(), "notes/missing.md"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("Read of a missing note = %v, want ErrNotExist", err)
	}
}

func TestFindOrCreateDistinguishesNewNotesAndErrors(t *testing.T) {
	s := newStubbedLinks(t)
	if _, found, err := s.FindOrCreate(t.Context(), "", "links", "invalid"); found || !errors.Is(err, address.ErrNotAURL) {
		t.Errorf("invalid address = %v, %v, want a parse error and no note", found, err)
	}
	failure := errors.New("the disk is full")
	s.space.Vault.SetError("Create", failure)
	for _, create := range []func() (Link, bool, error){
		func() (Link, bool, error) { return s.FindOrCreate(t.Context(), "", "links", "https://example.com/a") },
		func() (Link, bool, error) { return s.findOrCreateTitled(t.Context(), "links", "https://example.com/a") },
	} {
		if _, found, err := create(); found || !errors.Is(err, failure) {
			t.Errorf("failed creation = %v, %v, want no note and the disk error", found, err)
		}
	}
}

func TestFindOrCreateReadsTheNoteAtAConflictingPath(t *testing.T) {
	s := newStubbedLinks(t)
	const url = "https://example.com/one"
	made := s.create(t, url)
	getVault := s.Notes.getVault
	s.Notes.getVault = func(id domain.VaultID) Vault {
		vault := getVault(id)
		vault.Files = unindexedFiles{Files: vault.Files}
		return vault
	}
	s.space.Vault.SetError("Read", host.ErrNotExist)
	if _, found, err := s.FindOrCreate(t.Context(), "", "links", url); found || !errors.Is(err, host.ErrNotExist) {
		t.Errorf("conflicting path = %v, %v, want no note and the missing file error", found, err)
	}
	s.space.Vault.SetError("Read", nil)
	if got, found, err := s.FindOrCreate(t.Context(), "", "links", url); err != nil || !found || got.Path != made.Path {
		t.Errorf("conflicting link = %+v, %v, %v, want the existing note", got, found, err)
	}
	failure := errors.New("disk failure")
	s.space.Vault.SetError("Read "+made.Path, failure)
	if _, found, err := s.FindOrCreate(t.Context(), "", "links", url); found || !errors.Is(err, failure) {
		t.Errorf("unreadable note = %v, %v, want a read error", found, err)
	}
}

func TestFindByAddressSkipsMissingAndInvalidNotes(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/one")
	s.space.Vault.WriteFile("a.md", "---\ntype: link\nurl: 42\n---\n")
	s.space.Vault.WriteFile("b.md", "---\ntype: link\nurl: https://example.com/b\n---\n")
	s.space.Vault.SetError("Read b.md", host.ErrNotExist)
	got, found, err := s.FindOrCreate(t.Context(), "", "links", made.URL)
	if err != nil || !found || got.Path != made.Path {
		t.Errorf("FindOrCreate = %+v, %v, %v, want %s", got, found, err, made.Path)
	}
	failure := errors.New("disk failure")
	s.space.Vault.SetError("Read b.md", failure)
	if _, found, err := s.FindOrCreate(t.Context(), "", "links", made.URL); found || !errors.Is(err, failure) {
		t.Errorf("unreadable indexed note = %v, %v, want the read error", found, err)
	}
}

type rejectedPage struct{ err error }

func (p rejectedPage) RenderPlayerPage(string, string) ([]byte, error) { return nil, p.err }

func TestCreateStopsWhenThePlayerPageCannotBeRendered(t *testing.T) {
	s := newStubbedLinks(t)
	failure := errors.New("invalid player")
	s.Notes.pages = rejectedPage{err: failure}
	const video = "https://www.youtube.com/watch?v=tidalmill01"
	if _, written, err := writePage(t.Context(), s.Notes.pages, s.space.Folder, "mill", video); written || !errors.Is(err, failure) {
		t.Errorf("writePage = %v, %v, want a rendering error and no page", written, err)
	}
	_, err := s.Create(t.Context(), "", "links", video)
	if !errors.Is(err, failure) || len(s.space.Vault.ListPaths()) != 0 {
		t.Errorf("Create = %v, want the rendering error without a note", err)
	}
}

func TestSetAddressPreservesAnchoredFrontmatter(t *testing.T) {
	s := newStubbedLinks(t)
	made := Link{Path: "links/anchored.md"}
	s.space.Vault.WriteFile(made.Path, "---\ntype: link\nurl: &source https://example.com/a\noriginal: *source\n---\n")
	vault := s.Notes.getVault("")
	if err := setAddress(t.Context(), vault, made, mediaKey, "x"); err == nil {
		t.Error("setAddress rewrote anchored frontmatter")
	}
}

func TestEntropyReaderFillsTheBuffer(t *testing.T) {
	reader := entropyReader{fill: func(b []byte) { b[0] = 1 }}
	var data [2]byte
	if n, err := reader.Read(data[:]); err != nil || n != 2 || data[0] != 1 {
		t.Errorf("Read = %d, %v, %v, want the supplied entropy", n, err, data)
	}
}

type unindexedFiles struct{ Files }

func (unindexedFiles) ListPathsOfType(context.Context, domain.NoteType) ([]string, error) {
	return nil, nil
}

func TestReadReturnsTheErrorOfTheVault(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/")
	boom := errors.New("the vault is away")
	s.space.Vault.SetError("GetVault", boom)

	if _, err := s.Read(t.Context(), made.Path); !errors.Is(err, boom) {
		t.Errorf("Read = %v, want %v", err, boom)
	}
}

func TestCreateWithNoEntropyFailsAndCreatesNoNote(t *testing.T) {
	space := testsupport.NewSpace("Mills", testPluginID)
	hosted := NewTestHost(testsupport.NewSpaces(space), testsupport.NewQueue())
	hosted.Entropy = nil
	links := NewTestLinks(hosted, func() ports.Fetcher { return &stubFetcher{} }, func() fetch.Settings { return fetch.Settings{} })
	t.Cleanup(links.Close)

	if made, err := links.Create(t.Context(), "", "links", "https://example.com/a"); err == nil {
		t.Errorf("Create = %+v, want an error", made)
	}
	if paths := space.Vault.ListPaths(); len(paths) != 0 {
		t.Errorf("the vault has the notes %v, want none", paths)
	}
}

func TestCreateScansTheNote(t *testing.T) {
	s := newStubbedLinks(t)

	made := s.create(t, "https://example.com/a")

	if scans := s.space.Vault.ListScans(); len(scans) != 1 || !slices.Equal(scans[0], []string{made.Path}) {
		t.Errorf("the scans are %v, want one of %s", scans, made.Path)
	}
}

func TestCreateReturnsTheErrorOfThePageAndOfTheScan(t *testing.T) {
	s := newStubbedLinks(t)
	boom := errors.New("the host is away")

	s.space.Folder.SetError("Write", boom)
	if _, err := s.Create(t.Context(), "", "links", "https://www.youtube.com/watch?v=tidalmill01"); !errors.Is(err, boom) {
		t.Errorf("Create with a page that cannot be written = %v, want %v", err, boom)
	}
	s.space.Folder.SetError("Write", nil)
	s.space.Vault.SetError("Scan", boom)
	if _, err := s.Create(t.Context(), "", "links", "https://example.com/scan"); !errors.Is(err, boom) {
		t.Errorf("Create with a scan that fails = %v, want %v", err, boom)
	}
}

func TestFindOrCreateReturnsTheNoteOfTheAddressWhereverItIs(t *testing.T) {
	s := newStubbedLinks(t)
	first, isFound, err := s.FindOrCreate(t.Context(), "", "links", "https://example.com/one")
	if err != nil || isFound {
		t.Fatalf("the first FindOrCreate = %+v, %v, %v, want a new note", first, isFound, err)
	}
	content, _ := s.space.Vault.ReadContent(first.Path)
	s.space.Vault.Remove(first.Path)
	s.space.Vault.WriteFile("reading/tidal mill.md", content)

	second, isFound, err := s.FindOrCreate(t.Context(), "", "links", "https://example.com/one")

	if err != nil || !isFound || second.Path != "reading/tidal mill.md" {
		t.Errorf("the second FindOrCreate = %+v, %v, %v, want the moved note", second, isFound, err)
	}
	if paths := s.space.Vault.ListPaths(); len(paths) != 1 {
		t.Errorf("the vault has the notes %v, want one", paths)
	}
}

func TestFindOrCreateNamesThePathOfAFileThatIsNotTheNoteOfTheAddress(t *testing.T) {
	name, _, err := domain.CreateFilename("https://example.com/taken")
	if err != nil {
		t.Fatal(err)
	}
	path := "links/" + name + domain.NoteExtension
	for what, content := range map[string]string{
		"a note of its own":              "# Plain note\n",
		"a link note of another address": "---\ntype: link\nurl: https://example.com/other\n---\n",
	} {
		t.Run(what, func(t *testing.T) {
			s := newStubbedLinks(t)
			s.space.Vault.WriteFile(path, content)

			_, found, err := s.FindOrCreate(t.Context(), "", "links", "https://example.com/taken")

			if _, ok := errors.AsType[*PathTakenError](err); !ok || found || !strings.Contains(err.Error(), path) {
				t.Errorf("FindOrCreate = %v, want an error naming %s", err, path)
			}
			if after, _ := s.space.Vault.ReadContent(path); after != content {
				t.Errorf("%s reads %q, want it unchanged as %q", path, after, content)
			}
		})
	}
}

func TestFindOrCreateReturnsTheErrorOfTheIndex(t *testing.T) {
	s := newStubbedLinks(t)
	boom := errors.New("the index is away")
	s.space.Vault.SetError("ListPathsOfType", boom)

	if _, found, err := s.FindOrCreate(t.Context(), "", "links", "https://example.com/two"); found || !errors.Is(err, boom) {
		t.Errorf("FindOrCreate = %v, want %v", err, boom)
	}
}

func TestSetAddressWritesOnlyAChangedNote(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	vault := Vault{Files: s.space.Vault, Writer: s.space.Vault}
	boom := errors.New("the disk is full")
	s.space.Vault.WriteFile("links/unterminated.md", "---\ntype: link\n")
	s.space.Vault.WriteFile("links/broken.md", "---\ntype: link\nurl: [\n---\n")

	if err := setAddress(t.Context(), vault, Link{Path: "links/missing.md"}, mediaKey, "x"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("setAddress of a missing note = %v, want ErrNotExist", err)
	}
	if err := setAddress(t.Context(), vault, Link{Path: "links/unterminated.md"}, mediaKey, "x"); !errors.Is(err, markdown.ErrUnterminated) {
		t.Errorf("setAddress on unterminated frontmatter = %v, want ErrUnterminated", err)
	}
	if err := setAddress(t.Context(), vault, Link{Path: "links/broken.md"}, mediaKey, "x"); !errors.Is(err, markdown.ErrUnreadable) {
		t.Errorf("setAddress on malformed frontmatter = %v, want ErrUnreadable", err)
	}
	if err := setAddress(t.Context(), vault, made, mediaKey, ""); err != nil {
		t.Fatal(err)
	}
	s.space.Vault.SetError("Write", boom)
	if err := setAddress(t.Context(), vault, made, mediaKey, ""); err != nil {
		t.Errorf("setAddress with the value the note has wrote the note: %v", err)
	}
	if err := setAddress(t.Context(), vault, made, mediaKey, "plugin://plug/x"); !errors.Is(err, boom) {
		t.Errorf("setAddress = %v, want %v", err, boom)
	}
}
