package vaultnames_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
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
	page, err := files.ListFileChanges(t.Context(), host.FileChangeQuery{Since: host.FileChangeCursor{FeedID: "", Seq: 0}, Events: []string{host.EventFileAdded}, Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	page, err = files.ListFileChanges(t.Context(), host.FileChangeQuery{Since: host.FileChangeCursor{FeedID: page.Next.FeedID, Seq: 0}, Events: []string{host.EventFileAdded}, Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, change := range page.Changes {
		paths = append(paths, change.Path)
	}
	return paths
}

func TestFiles_ListsADecomposedNameAsTheComposedName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))

	paths := listPaths(t, files)

	if len(paths) != 1 || paths[0] != composed {
		t.Errorf("listed %q, want only %q", paths, composed)
	}
}

func TestFiles_ReadsAFileOfADecomposedNameByItsComposedNameAfterARestart(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))

	content, stat, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "one" || stat.Path != composed {
		t.Errorf("read = %q at %q, %v, want one at %q", content, stat.Path, err, composed)
	}
}

func TestFiles_WritesOverTheFileOfADecomposedNameAndMakesNoSecondFile(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))
	_, stat, err := files.Read(t.Context(), composed)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := files.Write(t.Context(), composed, []byte("two"), stat); err != nil {
		t.Fatal(err)
	}

	if got, _ := vault.ReadContent(decomposed); got != "two" {
		t.Errorf("the file of the decomposed name holds %q, want two", got)
	}
	if _, isThere := vault.ReadContent(composed); isThere {
		t.Error("a file of the composed name was made next to the file of the decomposed name")
	}
}

func TestFiles_RefusesToCreateAFileOfTheComposedNameOverOneOfTheDecomposedName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))

	err := files.Create(t.Context(), composed, []byte("two"))

	if !errors.Is(err, host.ErrAlreadyExists) {
		t.Errorf("create = %v, want %v", err, host.ErrAlreadyExists)
	}
	if _, isThere := vault.ReadContent(composed); isThere {
		t.Error("a file of the composed name was made next to the file of the decomposed name")
	}
}

func TestFiles_FollowsAFileRemadeWithTheComposedName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))
	if _, err := files.StatFile(t.Context(), composed); err != nil {
		t.Fatal(err)
	}
	vault.Remove(decomposed)
	vault.WriteFile(composed, "two")

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "two" {
		t.Errorf("read = %q, %v, want two", content, err)
	}
}

func TestFiles_ReportsAFileThatIsNotThereAsNotThere(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))

	_, err := files.StatFile(t.Context(), composed)

	if !errors.Is(err, host.ErrNotExist) {
		t.Errorf("stat = %v, want %v", err, host.ErrNotExist)
	}
}

func TestFiles_DoesNotReadTheFeedForAPlainName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(plain, "one")
	spy := &feedSpy{Files: vault.With(vaultID)}
	files := vaultnames.New().GetFiles(vaultID, spy)

	if _, err := files.StatFile(t.Context(), "Missing.md"); !errors.Is(err, host.ErrNotExist) {
		t.Fatal(err)
	}
	if err := files.Create(t.Context(), "Made.md", []byte("x")); err != nil {
		t.Fatal(err)
	}

	if spy.reads != 0 {
		t.Errorf("the feed was read %d times for plain names, want none", spy.reads)
	}
}

type feedSpy struct {
	ports.Files
	reads int
}

func (s *feedSpy) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	s.reads++
	return s.Files.ListFileChanges(ctx, q)
}

func TestTransfers_ReadsMovesAndRemovesAFileOfADecomposedNameByItsComposedName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	edge := vaultnames.New()
	files := edge.GetFiles(vaultID, vault.With(vaultID))
	transfers := edge.GetTransfers(vaultID, files, vault.With(vaultID))

	part, err := transfers.ReadBytes(t.Context(), composed, 0, 10)
	if err != nil || string(part.Content) != "one" || part.Stat.Path != composed {
		t.Fatalf("read = %q at %q, %v, want one at %q", part.Content, part.Stat.Path, err, composed)
	}
	if _, err := transfers.MoveFile(t.Context(), composed, "Moved.md", nil); err != nil {
		t.Fatalf("move: %v", err)
	}
	if got, _ := vault.ReadContent("Moved.md"); got != "one" {
		t.Errorf("the moved file holds %q, want one", got)
	}
}

func TestTransfers_RemovesAFileOfADecomposedNameByItsComposedName(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	edge := vaultnames.New()
	files := edge.GetFiles(vaultID, vault.With(vaultID))
	transfers := edge.GetTransfers(vaultID, files, vault.With(vaultID))

	if _, err := transfers.RemoveFile(t.Context(), composed, nil); err != nil {
		t.Fatal(err)
	}

	if _, isThere := vault.ReadContent(decomposed); isThere {
		t.Error("the file of the decomposed name is still there")
	}
}

type scriptedFeed struct {
	ports.Files
	handler func(q host.FileChangeQuery) (host.FileChangePage, error)
}

func (f *scriptedFeed) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	return f.handler(q)
}

func TestFiles_ReadsPlainNameDirectlyWithoutZeroingResult(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(plain, "hello")
	files := vaultnames.New().GetFiles(vaultID, vault.With(vaultID))

	content, stat, err := files.Read(t.Context(), plain)
	if err != nil || string(content) != "hello" || stat.Path != plain {
		t.Errorf("Read(%q) = %q, %+v, %v", plain, content, stat, err)
	}
}

func TestFiles_RefreshesForDecomposedInputPath(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	spy := &feedSpy{Files: vault.With(vaultID)}
	files := vaultnames.New().GetFiles(vaultID, spy)

	if _, err := files.StatFile(t.Context(), decomposed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("StatFile = %v, want ErrNotExist", err)
	}
	if spy.reads == 0 {
		t.Error("expected feed refresh for non-NFC path")
	}
}

func TestFiles_ObservePopulatesTableAndCreateSkipsRefreshWhenKnown(t *testing.T) {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "one")
	spy := &feedSpy{Files: vault.With(vaultID)}
	files := vaultnames.New().GetFiles(vaultID, spy)

	_ = listPaths(t, files)
	spy.reads = 0

	content, _, err := files.Read(t.Context(), composed)
	if err != nil || string(content) != "one" {
		t.Fatalf("Read = %q, %v, want one", content, err)
	}
	if spy.reads != 0 {
		t.Errorf("Read refreshed feed %d times after ListFileChanges observed the name", spy.reads)
	}

	if err := files.Create(t.Context(), composed, []byte("two")); !errors.Is(err, host.ErrAlreadyExists) {
		t.Fatalf("Create = %v, want ErrAlreadyExists", err)
	}
	if spy.reads != 0 {
		t.Errorf("Create refreshed feed %d times when name was already known", spy.reads)
	}
}

func TestFiles_ApplySortsBySeqHandlesPlainAndRemovalAndStaleSourceCleanup(t *testing.T) {
	t.Run("sorts changes by Seq ascending", func(t *testing.T) {
		vault := hosttest.New(string(vaultID))
		vault.WriteFile(decomposed, "decomposed")
		vault.WriteFile(composed, "composed")
		step := 0
		feed := &scriptedFeed{
			Files: vault.With(vaultID),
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
		vault := hosttest.New(string(vaultID))
		vault.WriteFile(decomposed, "from-decomposed")
		feed := &scriptedFeed{
			Files: vault.With(vaultID),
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
		vault := hosttest.New(string(vaultID))
		vault.WriteFile(decomposed, "one")
		var queries []host.FileChangeQuery
		call := 0
		feed := &scriptedFeed{
			Files: vault.With(vaultID),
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
		vault.Remove(decomposed)
		vault.WriteFile(composed, "after-reset")

		if content, _, err := files.Read(t.Context(), composed); err != nil || string(content) != "after-reset" {
			t.Fatalf("Read after reset = %q, %v, want after-reset", content, err)
		}
	})

	t.Run("reset clears bySource as well as byName", func(t *testing.T) {
		vault := hosttest.New(string(vaultID))
		vault.WriteFile(decomposed, "v2")
		call := 0
		feed := &scriptedFeed{
			Files: vault.With(vaultID),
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
		vault.Remove(decomposed)
		if _, err := files.StatFile(t.Context(), composed); !errors.Is(err, host.ErrNotExist) {
			t.Fatalf("StatFile after remove = %v, want ErrNotExist", err)
		}
		vault.WriteFile(decomposed, "v2")
		if content, _, err := files.Read(t.Context(), composed); err != nil || string(content) != "v2" {
			t.Fatalf("Read = %q, %v, want v2", content, err)
		}
		if call != 7 {
			t.Errorf("feed calls = %d, want 7 (bySource cleared on reset)", call)
		}
	})

	t.Run("load errors and mid-load reset propagate from Create", func(t *testing.T) {
		boom := errors.New("feed failed")
		vault := hosttest.New(string(vaultID))

		headStep := 0
		headErr := vaultnames.New().GetFiles(vaultID, &scriptedFeed{
			Files: vault.With(vaultID),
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
			Files: vault.With(vaultID),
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
			Files: vault.With(vaultID),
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
		vault := hosttest.New(string(vaultID))
		call := 0
		feed := &scriptedFeed{
			Files: vault.With(vaultID),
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

		vault.WriteFile(decomposed, "partial")
		if _, err := files.StatFile(t.Context(), composed); !errors.Is(err, host.ErrNotExist) {
			t.Errorf("StatFile on partial refresh failure = %v, want ErrNotExist", err)
		}
	})
}
