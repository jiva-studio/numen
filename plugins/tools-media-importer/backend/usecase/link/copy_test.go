package link

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

func TestACopyThatFailsReturnsTheErrorAndLetsTheNextRun(t *testing.T) {
	boom := errors.New("the host is away")
	video := fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"}
	for name, one := range map[string]struct {
		fail, mend func(s *stubbedLinks, made Link)
		want       error
		size       int64
	}{
		"the list of the folder": {
			fail: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("List", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("List", nil) }, want: boom,
		},
		"the address": {
			fail: func(s *stubbedLinks, _ Link) { s.fetcher.canCopy = false },
			mend: func(s *stubbedLinks, _ Link) { s.fetcher.canCopy = true }, want: ErrNotCopyable,
		},
		"the metadata": {
			fail: func(s *stubbedLinks, _ Link) { s.fetcher.metaErr = boom },
			mend: func(s *stubbedLinks, _ Link) { s.fetcher.metaErr = nil }, want: boom,
		},
		"the largest size": {
			fail: func(s *stubbedLinks, _ Link) { s.setSettings(fetch.Settings{CopyMaxSize: 3}) },
			mend: func(s *stubbedLinks, _ Link) { s.setSettings(fetch.Settings{CopyMaxSize: 4}) }, want: ErrTooLarge, size: 4,
		},
		"the largest size of one byte": {
			fail: func(s *stubbedLinks, _ Link) { s.setSettings(fetch.Settings{CopyMaxSize: 1}) },
			mend: func(s *stubbedLinks, _ Link) { s.setSettings(fetch.Settings{}) }, want: ErrTooLarge, size: 4,
		},
		"the turn": {
			fail: func(s *stubbedLinks, _ Link) { s.queue.SetError("EnqueueWork", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.queue.SetError("EnqueueWork", nil) }, want: boom,
		},
		"the partial file": {
			fail: func(s *stubbedLinks, made Link) { s.space.Folder.SetError("Delete "+made.Key+partExt, boom) },
			mend: func(s *stubbedLinks, made Link) { s.space.Folder.SetError("Delete "+made.Key+partExt, nil) }, want: boom,
		},
		"the append": {
			fail: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("Append", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("Append", nil) }, want: boom,
		},
		"the download": {
			fail: func(s *stubbedLinks, _ Link) { s.fetcher.copyErr = boom },
			mend: func(s *stubbedLinks, _ Link) { s.fetcher.copyErr = nil }, want: boom,
		},
		"the rename": {
			fail: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("Rename", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.space.Folder.SetError("Rename", nil) }, want: boom,
		},
		"the note": {
			fail: func(s *stubbedLinks, _ Link) { s.space.Vault.SetError("Write", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.space.Vault.SetError("Write", nil) }, want: boom, size: 4,
		},
		"the end of the turn": {
			fail: func(s *stubbedLinks, _ Link) { s.queue.SetError("Release", boom) },
			mend: func(s *stubbedLinks, _ Link) { s.queue.SetError("Release", nil) }, want: boom, size: 4,
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStubbedLinks(t)
			s.fetcher.copyRes = video
			made := s.create(t, "https://example.com/a")
			one.fail(s, made)

			if size, err := s.Copy(t.Context(), made, fetch.MediaVideo); !errors.Is(err, one.want) || size != one.size {
				t.Errorf("Copy = (%d, %v), want (%d, %v)", size, err, one.size, one.want)
			}
			if works, releases := s.queue.ListWorks(); len(works) != releases {
				t.Errorf("%d of the %d turns are released", releases, len(works))
			}

			one.mend(s, made)
			if size, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil || size != 4 {
				t.Errorf("the next Copy = (%d, %v), want 4 bytes", size, err)
			}
			if got, want := s.listFiles(t), []string{made.Key + ".video.mp4"}; !slices.Equal(got, want) {
				t.Errorf("the folder has %v, want %v", got, want)
			}
		})
	}
}

func TestACopyReleasesTheTurnItGot(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")

	if _, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}

	if works, releases := s.queue.ListWorks(); len(works) != 1 || !works[0].IsUserStarted || releases != 1 {
		t.Errorf("the works are %+v with %d released turns, want one work of the user and its turn released", works, releases)
	}
}

func TestACopyInAFileThatIsNotPlayedFailsAndIsRemoved(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.fetcher.copyRes = fetch.Copy{MediaType: "application/octet-stream", Extension: ".exe"}

	size, err := s.Copy(t.Context(), made, fetch.MediaVideo)

	if err == nil || !strings.Contains(err.Error(), ".exe") || size != 0 {
		t.Errorf("Copy = (%d, %v), want an error naming .exe", size, err)
	}
	if files := s.listFiles(t); len(files) != 0 {
		t.Errorf("the folder has %v, want nothing", files)
	}
}

func TestCopyWhileAnotherRunCopiesReturnsErrBeingFetched(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.MediaCopy.claims.claim(made)

	if size, err := s.Copy(t.Context(), made, fetch.MediaVideo); !errors.Is(err, ErrBeingFetched) || size != 0 {
		t.Errorf("Copy = (%d, %v), want (0, ErrBeingFetched)", size, err)
	}
}

func TestAnEmptyCopyIsDownloadedAgain(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.writeFile(t, made.Key+".video.mp4", "")

	if size, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil || size != 4 || s.fetcher.downloads.Load() != 1 {
		t.Errorf("Copy = (%d, %v) after %d downloads, want 4 bytes after one", size, err, s.fetcher.downloads.Load())
	}
}

func TestACopyOfOneByteIsReportedAndStored(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.setSettings(fetch.Settings{CopyMaxSize: 1})
	s.fetcher.meta, s.fetcher.copyBytes = fetch.Metadata{Bytes: 1}, []byte{0x7f}

	for range 2 {
		if size, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil || size != 1 || s.fetcher.downloads.Load() != 1 {
			t.Fatalf("Copy = (%d, %v) after %d downloads, want one byte after one", size, err, s.fetcher.downloads.Load())
		}
	}

	var counts [][2]int64
	for _, one := range s.queue.ListReports() {
		counts = append(counts, [2]int64{one.CompletedCount, one.TotalCount})
	}
	if want := [][2]int64{{0, 0}, {1, 1}}; !slices.Equal(counts, want) {
		t.Errorf("the task was reported at %v, want %v", counts, want)
	}
}

func TestBeginCopyReportsZeroBytesForANewTask(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	task, size, err := s.beginCopy(t.Context(), made, fetch.MediaVideo)
	if err != nil || task == nil || size != 0 {
		t.Fatalf("beginCopy = %v, %d, %v, want a new task with zero bytes", task, size, err)
	}
	if _, err := s.endCopy(t.Context(), made, fetch.MediaVideo, *task); err != nil {
		t.Fatal(err)
	}
}

func TestStartMediaCopyOfAnAddressNothingCopiesShowsNoTask(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.fetcher.canCopy = false

	if _, isStarted, err := s.StartMediaCopy(t.Context(), made, fetch.MediaVideo); !errors.Is(err, ErrNotCopyable) || isStarted {
		t.Errorf("StartMediaCopy = %v, %v, want ErrNotCopyable", isStarted, err)
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the tasks %+v were shown for a copy that never started", reports)
	}
}

func TestBackgroundCopiesReportTheDownloadFailure(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.fetcher.copyErr = errors.New("the site is away")
	s.StartCopy(t.Context(), made, fetch.MediaVideo)
	s.wg.Wait()
	if _, started, err := s.StartMediaCopy(t.Context(), made, fetch.MediaVideo); !started || err != nil {
		t.Fatalf("StartMediaCopy = %v, %v, want a started copy", started, err)
	}
	s.wg.Wait()
	if errors := s.takeFailures(); !slices.Equal(errors, []string{"copy the video of " + made.Path, "copy the video of " + made.Path}) {
		t.Errorf("reported %v, want both copy failures", errors)
	}
}

func TestStoreWriterReportsNoBytesOnAChunkFailure(t *testing.T) {
	failure := errors.New("the disk is full")
	writer := storeWriter{appendChunk: func([]byte) error { return failure }}
	if n, err := writer.Write(make([]byte, copyChunk)); n != 0 || !errors.Is(err, failure) {
		t.Errorf("Write = %d, %v, want no bytes and the disk error", n, err)
	}
}

func TestDeleteCopyChecksReferencesAfterAMissingNote(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	if _, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}
	shared := s.create(t, "https://example.com/b")
	content, _ := s.space.Vault.ReadContent(made.Path)
	s.space.Vault.WriteFile(shared.Path, content)
	s.space.Vault.WriteFile("a.md", "---\ntype: link\nurl: https://example.com/a\n---\n")
	s.space.Vault.SetError("Read a.md", host.ErrNotExist)
	if err := s.DeleteCopy(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if files := s.listFiles(t); len(files) != 1 {
		t.Errorf("the shared copy was lost after a missing note: %v", files)
	}
}

func TestDeleteCopyReturnsTheErrorOfTheHostAndLetsTheNextRun(t *testing.T) {
	boom := errors.New("the host is away")
	const otherNote = "other/mill.md"
	for name, setError := range map[string]func(s *stubbedLinks, made Link, err error){
		"the list of the folder": func(s *stubbedLinks, _ Link, err error) { s.space.Folder.SetError("List", err) },
		"the list of the notes":  func(s *stubbedLinks, _ Link, err error) { s.space.Vault.SetError("ListPathsOfType", err) },
		"another note":           func(s *stubbedLinks, _ Link, err error) { s.space.Vault.SetError("Read "+otherNote, err) },
		"the file": func(s *stubbedLinks, made Link, err error) {
			s.space.Folder.SetError("Delete "+made.Key+".video.mp4", err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStubbedLinks(t)
			made := s.create(t, "https://example.com/a")
			s.space.Vault.WriteFile(otherNote, "---\ntype: link\nurl: https://example.com/other\n---\n")
			if _, err := s.Copy(t.Context(), made, fetch.MediaVideo); err != nil {
				t.Fatal(err)
			}
			setError(s, made, boom)

			if err := s.DeleteCopy(t.Context(), made); !errors.Is(err, boom) {
				t.Errorf("DeleteCopy = %v, want %v", err, boom)
			}

			setError(s, made, nil)
			if err := s.DeleteCopy(t.Context(), made); err != nil || len(s.listFiles(t)) != 0 {
				t.Errorf("the next DeleteCopy = %v with the files %v, want none", err, s.listFiles(t))
			}
		})
	}
}

func TestDeleteCopyWithNoCopyReadsNoOtherNote(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.space.Vault.SetError("ListPathsOfType", errors.New("the index is away"))

	if err := s.DeleteCopy(t.Context(), made); err != nil {
		t.Errorf("DeleteCopy with no copy = %v", err)
	}
}

func TestDeleteCopyOfAMissingNoteFails(t *testing.T) {
	s := newStubbedLinks(t)

	if err := s.DeleteCopy(t.Context(), Link{Path: "links/missing.md", Key: "k1"}); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("DeleteCopy = %v, want ErrNotExist", err)
	}
}

func TestDeleteCopyCanceledWhileACopyRunsKeepsTheClaimOfTheCopy(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.MediaCopy.claims.claim(made)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := s.DeleteCopy(ctx, made); !errors.Is(err, context.Canceled) || s.MediaCopy.claims.claim(made) {
		t.Errorf("DeleteCopy = %v, want it canceled with the claim held", err)
	}
}

func TestACopyOfARemovedNoteIsDeleted(t *testing.T) {
	s := newStubbedLinks(t)
	s.writeFile(t, "k1.video.mp4", "data")

	if err := s.deleteUnreferencedCopies(t.Context(), Link{Path: "links/gone.md", Key: "k1"}); err != nil {
		t.Fatal(err)
	}

	if files := s.listFiles(t); len(files) != 0 {
		t.Errorf("the folder has %v, want nothing", files)
	}
}
