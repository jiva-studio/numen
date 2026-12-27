package vaultnames_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	vaultID    domain.VaultID = "garden"
	plain      string         = "Plan.md"
	composed   string         = "\u0419ога и \u0451ж.md"
	decomposed string         = "\u0418\u0306ога и \u0435\u0308ж.md"
)

func listPaths(t *testing.T, files ports.Files) []string {
	t.Helper()
	page, err := files.ListFileChanges(t.Context(), host.FileChangeQuery{Since: host.FileChangeCursor{FeedID: "feed", Seq: 0}, Events: []string{host.EventFileAdded}, Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, change := range page.Changes {
		paths = append(paths, change.Path)
	}
	return paths
}

func openDecomposed(t *testing.T) (*vaultnames.Edge, ports.Files, *diskStub) {
	t.Helper()
	disk, edge := newDiskStub(map[string]string{decomposed: "one"}), vaultnames.New()
	return edge, edge.GetFiles(vaultID, createPagedFeed(t, disk, createLoad(createChange(host.EventFileAdded, 1, 1, decomposed))...)), disk
}

func assertFiles(t *testing.T, disk *diskStub, want map[string]string) {
	t.Helper()
	if !maps.Equal(disk.files, want) {
		t.Errorf("the disk has %q, want %q", disk.files, want)
	}
}

func TestFiles_ListsADecomposedNameAsTheComposedName(t *testing.T) {
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, newDiskStub(nil), createPage(createChange(host.EventFileAdded, 1, 1, decomposed))))

	paths := listPaths(t, files)

	if len(paths) != 1 || paths[0] != composed {
		t.Errorf("listed %q, want only %q", paths, composed)
	}
}

func TestFiles_ReadsAFileOfADecomposedNameByItsComposedNameAfterARestart(t *testing.T) {
	_, files, _ := openDecomposed(t)

	content, stat, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "one" || stat.Path != composed {
		t.Errorf("read = %q at %q, %v, want one at %q", content, stat.Path, err, composed)
	}
}

func TestFiles_WritesOverTheFileOfADecomposedNameAndMakesNoSecondFile(t *testing.T) {
	_, files, disk := openDecomposed(t)

	stat, err := files.Write(t.Context(), composed, []byte("two"), domain.FileStat{})

	if err != nil || stat.Path != composed {
		t.Errorf("write = %q, %v, want %q", stat.Path, err, composed)
	}
	assertFiles(t, disk, map[string]string{decomposed: "two"})
}

func TestFiles_CreatesUnderTheDecomposedNameOfTheDiskAndReturnsItsError(t *testing.T) {
	_, files, disk := openDecomposed(t)
	disk.createErr = host.ErrAlreadyExists

	err := files.Create(t.Context(), composed, []byte("two"))

	if !errors.Is(err, host.ErrAlreadyExists) {
		t.Errorf("create = %v, want %v", err, host.ErrAlreadyExists)
	}
	if want := []string{decomposed}; !slices.Equal(disk.targets, want) {
		t.Errorf("created %q, want %q", disk.targets, want)
	}
}

func TestFiles_FollowsAFileRemadeWithTheComposedName(t *testing.T) {
	disk := newDiskStub(map[string]string{decomposed: "one"})
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, disk, append(
		createLoad(createChange(host.EventFileAdded, 1, 1, decomposed)),
		createPage(createChange(host.EventFileRemoved, 1, 2, decomposed), createChange(host.EventFileAdded, 2, 3, composed)),
	)...))
	if _, err := files.StatFile(t.Context(), composed); err != nil {
		t.Fatal(err)
	}
	disk.files = map[string]string{composed: "two"}

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "two" {
		t.Errorf("read = %q, %v, want two", content, err)
	}
}

func TestFiles_ReadsTheNamesForAMissingFileOfEitherForm(t *testing.T) {
	for _, path := range []string{composed, decomposed} {
		files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, newDiskStub(nil), createLoad()...))

		_, err := files.StatFile(t.Context(), path)

		if !errors.Is(err, host.ErrNotExist) {
			t.Errorf("stat of %q = %v, want %v", path, err, host.ErrNotExist)
		}
	}
}

func TestFiles_DoesNotReadTheFeedForAPlainName(t *testing.T) {
	disk := newDiskStub(map[string]string{plain: "hello"})
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, disk))

	content, stat, err := files.Read(t.Context(), plain)
	if err != nil || string(content) != "hello" || stat.Path != plain {
		t.Errorf("Read(%q) = %q, %+v, %v", plain, content, stat, err)
	}
	if _, err := files.StatFile(t.Context(), "Missing.md"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("stat of a missing file = %v, want %v", err, host.ErrNotExist)
	}
	if err := files.Create(t.Context(), "Made.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	assertFiles(t, disk, map[string]string{plain: "hello", "Made.md": "x"})
}

func TestTransfers_ReadsAndMovesAFileOfADecomposedNameByItsComposedName(t *testing.T) {
	edge, files, disk := openDecomposed(t)
	transfers := edge.GetTransfers(vaultID, files, disk)

	part, err := transfers.ReadBytes(t.Context(), composed, 0, 10)
	if err != nil || string(part.Content) != "one" || part.Stat.Path != composed {
		t.Fatalf("read = %q at %q, %v, want one at %q", part.Content, part.Stat.Path, err, composed)
	}
	if _, err := transfers.MoveFile(t.Context(), composed, "Moved.md", nil); err != nil {
		t.Fatalf("move: %v", err)
	}
	assertFiles(t, disk, map[string]string{"Moved.md": "one"})
}

func TestTransfers_RemovesAFileOfADecomposedNameByItsComposedName(t *testing.T) {
	edge, files, disk := openDecomposed(t)
	disk.files[plain] = "two"

	if _, err := edge.GetTransfers(vaultID, files, disk).RemoveFile(t.Context(), composed, nil); err != nil {
		t.Fatal(err)
	}

	assertFiles(t, disk, map[string]string{plain: "two"})
}

func TestTransfers_PlacesAFileUnderTheDecomposedNameOfTheDisk(t *testing.T) {
	edge, files, disk := openDecomposed(t)
	disk.createErr = host.ErrAlreadyExists

	stat, err := edge.GetTransfers(vaultID, files, disk).PlaceFile(t.Context(), "note.part", composed, "hash of the note", nil)

	if !errors.Is(err, host.ErrAlreadyExists) || stat.Path != composed {
		t.Errorf("place = %q, %v, want %q and %v", stat.Path, err, composed, host.ErrAlreadyExists)
	}
	if want := []string{decomposed}; !slices.Equal(disk.targets, want) {
		t.Errorf("placed %q, want %q", disk.targets, want)
	}
}

func TestFiles_KnowsTheNamesOfTheChangesItListed(t *testing.T) {
	disk := newDiskStub(map[string]string{decomposed: "one"})
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, disk, createPage(createChange(host.EventFileAdded, 1, 1, decomposed))))
	_ = listPaths(t, files)

	content, _, err := files.Read(t.Context(), composed)
	if err != nil || string(content) != "one" {
		t.Errorf("read = %q, %v, want one", content, err)
	}
	if err := files.Create(t.Context(), composed, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if want := []string{decomposed}; !slices.Equal(disk.targets, want) {
		t.Errorf("created %q, want %q", disk.targets, want)
	}
}

func TestFiles_ApplySortsBySeqHandlesPlainAndRemovalAndStaleSourceCleanup(t *testing.T) {
	t.Run("sorts changes by Seq ascending", func(t *testing.T) {
		disk := newDiskStub(map[string]string{decomposed: "decomposed", composed: "composed"})
		step := 0
		feed := &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				step++
				if step == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f", Seq: 2}}, nil
				}
				return host.FileChangePage{
					Changes: []host.FileChange{
						{Seq: 2, Event: host.EventFileRemoved, SourceID: 1, Path: decomposed},
						{Seq: 1, Event: host.EventFileAdded, SourceID: 1, Path: decomposed},
					},
					Next: host.FileChangeCursor{FeedID: "f", Seq: 2},
				}, nil
			},
		}
		files := vaultnames.New().GetFiles(vaultID, feed)
		if _, err := files.ListFileChanges(t.Context(), host.FileChangeQuery{}); err != nil {
			t.Fatal(err)
		}
		if _, err := files.ListFileChanges(t.Context(), host.FileChangeQuery{}); err != nil {
			t.Fatal(err)
		}

		content, _, err := files.Read(t.Context(), composed)
		if err != nil || string(content) != "composed" {
			t.Errorf("Read = %q, %v, want composed (Seq 2 removal after Seq 1 add)", content, err)
		}
	})

	t.Run("continues past plain files and ignores composed adds and clears removed source", func(t *testing.T) {
		disk := newDiskStub(map[string]string{decomposed: "from-decomposed"})
		feed := &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				return host.FileChangePage{
					Changes: []host.FileChange{
						{Seq: 1, Event: host.EventFileAdded, SourceID: 1, Path: plain},
						{Seq: 2, Event: host.EventFileAdded, SourceID: 2, Path: decomposed},
						{Seq: 3, Event: host.EventFileRemoved, SourceID: 2, Path: decomposed},
						{Seq: 4, Event: host.EventFileAdded, SourceID: 3, Path: composed},
						{Seq: 5, Event: host.EventFileAdded, SourceID: 4, Path: decomposed},
						{Seq: 6, Event: host.EventFileRemoved, SourceID: 2, Path: "other.md"},
						{Seq: 7, Event: host.EventFileRemoved, SourceID: 3, Path: composed},
					},
					Next: host.FileChangeCursor{FeedID: "f", Seq: 7},
				}, nil
			},
		}
		files := vaultnames.New().GetFiles(vaultID, feed)
		if _, err := files.ListFileChanges(t.Context(), host.FileChangeQuery{}); err != nil {
			t.Fatal(err)
		}

		content, _, err := files.Read(t.Context(), composed)
		if err != nil || string(content) != "from-decomposed" {
			t.Errorf("Read = %q, %v, want from-decomposed", content, err)
		}
	})
}

func TestFiles_RefreshLoadResetCursorAndErrorPaths(t *testing.T) {
	t.Run("load uses zero Seq and Limit, then refresh uses saved cursor and handles reset", func(t *testing.T) {
		disk := newDiskStub(map[string]string{decomposed: "one"})
		var queries []host.FileChangeQuery
		call := 0
		feed := &scriptedFeed{
			Files: disk,
			handler: func(q host.FileChangeQuery) (host.FileChangePage, error) {
				queries = append(queries, q)
				call++
				switch call {
				case 1:
					if q.Since.Seq != 0 || q.Limit != 0 {
						t.Errorf("load head query = %+v, want Seq 0 and Limit 0", q)
					}
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				case 2:
					if q.Since.FeedID != "f1" || q.Since.Seq != 0 || q.Limit != 0 {
						t.Errorf("load page query = %+v, want FeedID f1, Seq 0, Limit 0", q)
					}
					return host.FileChangePage{
						Changes: []host.FileChange{{Seq: 1, Event: host.EventFileAdded, SourceID: 1, Path: decomposed}},
						Next:    host.FileChangeCursor{FeedID: "f1", Seq: 1},
					}, nil
				case 3:
					if q.Since.FeedID != "f1" || q.Since.Seq != 1 || len(q.Events) != 4 {
						t.Errorf("query after the load = %+v, want cursor f1:1, 4 events", q)
					}
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				case 4:
					if q.Since.FeedID != "f1" || q.Since.Seq != 1 || q.Limit != 0 || len(q.Events) != 4 {
						t.Errorf("refresh 1 query = %+v, want cursor f1:1, Limit 0, 4 events", q)
					}
					return host.FileChangePage{
						Next:    host.FileChangeCursor{FeedID: "f1", Seq: 5},
						HasMore: true,
					}, nil
				case 5:
					if q.Since.FeedID != "f1" || q.Since.Seq != 5 {
						t.Errorf("refresh 1 page 2 query = %+v, want cursor f1:5", q)
					}
					return host.FileChangePage{IsReset: true}, nil
				case 6:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}}, nil
				case 7:
					return host.FileChangePage{
						Changes: nil,
						Next:    host.FileChangeCursor{FeedID: "f2", Seq: 1},
					}, nil
				default:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}}, nil
				}
			},
		}
		files := vaultnames.New().GetFiles(vaultID, feed)

		if content, _, err := files.Read(t.Context(), composed); err != nil || string(content) != "one" {
			t.Fatalf("first Read = %q, %v", content, err)
		}
		delete(disk.files, decomposed)
		disk.files[composed] = "after-reset"

		if content, _, err := files.Read(t.Context(), composed); err != nil || string(content) != "after-reset" {
			t.Fatalf("Read after reset = %q, %v, want after-reset", content, err)
		}
	})

	t.Run("reset clears bySource as well as byName", func(t *testing.T) {
		disk := newDiskStub(map[string]string{decomposed: "v2"})
		call := 0
		feed := &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				call++
				switch call {
				case 1:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				case 2:
					return host.FileChangePage{
						Changes: []host.FileChange{{Seq: 1, Event: host.EventFileAdded, SourceID: 1, Path: decomposed}},
						Next:    host.FileChangeCursor{FeedID: "f1", Seq: 1},
					}, nil
				case 3:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				case 4:
					return host.FileChangePage{IsReset: true}, nil
				case 5:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 2}}, nil
				case 6:
					return host.FileChangePage{
						Changes: []host.FileChange{
							{Seq: 1, Event: host.EventFileAdded, SourceID: 2, Path: decomposed},
							{Seq: 2, Event: host.EventFileRemoved, SourceID: 1, Path: "stale.md"},
						},
						Next: host.FileChangeCursor{FeedID: "f2", Seq: 2},
					}, nil
				default:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 2}}, nil
				}
			},
		}
		files := vaultnames.New().GetFiles(vaultID, feed)
		if _, err := files.StatFile(t.Context(), composed); err != nil {
			t.Fatal(err)
		}
		delete(disk.files, decomposed)
		if _, err := files.StatFile(t.Context(), composed); !errors.Is(err, host.ErrNotExist) {
			t.Fatalf("StatFile after remove = %v, want ErrNotExist", err)
		}
		disk.files[decomposed] = "v2"
		if content, _, err := files.Read(t.Context(), composed); err != nil || string(content) != "v2" {
			t.Fatalf("Read = %q, %v, want v2", content, err)
		}
		if call != 7 {
			t.Errorf("feed calls = %d, want 7 (bySource cleared on reset)", call)
		}
	})

	t.Run("load errors and mid-load reset propagate from Create", func(t *testing.T) {
		boom := errors.New("feed failed")
		disk := newDiskStub(map[string]string{})

		headStep := 0
		headErr := vaultnames.New().GetFiles(vaultID, &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				headStep++
				if headStep == 1 {
					return host.FileChangePage{}, boom
				}
				return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 0}}, nil
			},
		})
		if err := headErr.Create(t.Context(), composed, []byte("x")); !errors.Is(err, boom) {
			t.Errorf("head error = %v, want %v", err, boom)
		}

		step := 0
		pageErr := vaultnames.New().GetFiles(vaultID, &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				step++
				if step == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				}
				return host.FileChangePage{}, boom
			},
		})
		if err := pageErr.Create(t.Context(), composed, []byte("x")); !errors.Is(err, boom) {
			t.Errorf("page error = %v, want %v", err, boom)
		}

		step = 0
		midReset := vaultnames.New().GetFiles(vaultID, &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				step++
				if step == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}}, nil
				}
				return host.FileChangePage{IsReset: true}, nil
			},
		})
		if err := midReset.Create(t.Context(), composed, []byte("x")); err == nil {
			t.Error("mid-load reset must return error")
		}
	})

	t.Run("refresh error after load propagates from Create and aborts run retry", func(t *testing.T) {
		boom := errors.New("refresh failed")
		disk := newDiskStub(map[string]string{})
		call := 0
		feed := &scriptedFeed{
			Files: disk,
			handler: func(host.FileChangeQuery) (host.FileChangePage, error) {
				call++
				switch call {
				case 1:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 0}}, nil
				case 2:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 0}}, nil
				case 3:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1", Seq: 0}}, nil
				case 4:
					return host.FileChangePage{}, boom
				case 5:
					return host.FileChangePage{
						Changes: []host.FileChange{{Seq: 1, Event: host.EventFileAdded, SourceID: 9, Path: decomposed}},
						Next:    host.FileChangeCursor{FeedID: "f1", Seq: 1},
						HasMore: true,
					}, nil
				default:
					return host.FileChangePage{}, boom
				}
			},
		}
		files := vaultnames.New().GetFiles(vaultID, feed)
		if _, err := files.StatFile(t.Context(), composed); !errors.Is(err, host.ErrNotExist) {
			t.Fatalf("initial StatFile = %v, want ErrNotExist", err)
		}

		if err := files.Create(t.Context(), composed, []byte("x")); !errors.Is(err, boom) {
			t.Errorf("Create refresh err = %v, want %v", err, boom)
		}

		disk.files[decomposed] = "partial"
		if _, err := files.StatFile(t.Context(), composed); !errors.Is(err, host.ErrNotExist) {
			t.Errorf("StatFile on partial refresh failure = %v, want ErrNotExist", err)
		}
	})
}
