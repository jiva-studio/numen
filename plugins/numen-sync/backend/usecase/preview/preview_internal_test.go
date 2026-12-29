package preview

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type stubHeads struct {
	heads []ports.Head
	err   error
}

func (s stubHeads) Execute(context.Context, string) ([]ports.Head, error) {
	return s.heads, s.err
}

type stubHost struct {
	ports.Host
	files ports.Files
}

func (s stubHost) GetFiles(domain.VaultID) ports.Files { return s.files }

type stubFiles struct {
	ports.Files
	onList func(call int, query host.FileChangeQuery) (host.FileChangePage, error)
	onStat func(path string) (domain.FileStat, error)
	calls  int
}

func (s *stubFiles) ListFileChanges(_ context.Context, query host.FileChangeQuery) (host.FileChangePage, error) {
	s.calls++
	return s.onList(s.calls, query)
}

func (s *stubFiles) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	return s.onStat(path)
}

func TestPreviewConnect_MatchesAllGroupsSortedAndPaginates(t *testing.T) {
	files := &stubFiles{
		onList: func(call int, query host.FileChangeQuery) (host.FileChangePage, error) {
			switch call {
			case 1:
				if query.Since.FeedID != "" || query.Since.Seq != 0 || query.Limit != 0 {
					t.Errorf("initial query = %+v, want empty cursor and limit 0", query)
				}
				return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "feed-1", Seq: 10}}, nil
			case 2:
				if query.Since.FeedID != "feed-1" || query.Since.Seq != 0 || query.Limit != 0 {
					t.Errorf("first page query = %+v, want feed-1 seq 0 limit 0", query)
				}
				return host.FileChangePage{
					Changes: []host.FileChange{
						{Path: "Z-same.md", Hash: "h-same"},
						{Path: "Z-local.md", Hash: "h-local"},
						{Path: "Z-differ.md", Hash: "h-local-d1"},
						{Path: "M-empty-remote.md", Hash: "h-local-only"},
						{Path: "ignored.tmp", Hash: "h-tmp"},
					},
					Next:    host.FileChangeCursor{FeedID: "feed-1", Seq: 5},
					HasMore: true,
				}, nil
			case 3:
				if query.Since != (host.FileChangeCursor{FeedID: "feed-1", Seq: 5}) {
					t.Errorf("second page cursor = %+v, want feed-1 seq 5", query.Since)
				}
				return host.FileChangePage{
					Changes: []host.FileChange{
						{Path: "A-same.md", Hash: "h-same"},
						{Path: "A-local.md", Hash: "h-local"},
						{Path: "A-differ.md", Hash: "h-local-d2"},
					},
					Next:    host.FileChangeCursor{FeedID: "feed-1", Seq: 10},
					HasMore: false,
				}, nil
			default:
				t.Fatalf("unexpected ListFileChanges call %d", call)
				return host.FileChangePage{}, nil
			}
		},
		onStat: func(path string) (domain.FileStat, error) {
			t.Errorf("unexpected StatFile(%q) when feed provided hashes", path)
			return domain.FileStat{}, errors.New("unexpected stat")
		},
	}

	remote := stubHeads{
		heads: []ports.Head{
			{Path: "Z-same.md", Hash: "h-same"},
			{Path: "A-same.md", Hash: "h-same"},
			{Path: "Z-differ.md", Hash: "h-remote-d1"},
			{Path: "A-differ.md", Hash: "h-remote-d2"},
			{Path: "M-empty-remote.md", Hash: ""},
			{Path: "Z-remote.md", Hash: "h-r1"},
			{Path: "A-remote.md", Hash: "h-r2"},
		},
	}

	got, err := NewPreviewConnect(Deps{Heads: remote, Host: stubHost{files: files}}).Execute(
		t.Context(), Input{VaultID: "v1", RemoteID: "r1"},
	)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	wantSame := []string{"A-same.md", "Z-same.md"}
	wantLocal := []string{"A-local.md", "M-empty-remote.md", "Z-local.md"}
	wantRemote := []string{"A-remote.md", "Z-remote.md"}
	wantDiffer := []string{"A-differ.md", "Z-differ.md"}
	if !slices.Equal(got.Same, wantSame) {
		t.Errorf("Same = %v, want %v", got.Same, wantSame)
	}
	if !slices.Equal(got.LocalOnly, wantLocal) {
		t.Errorf("LocalOnly = %v, want %v", got.LocalOnly, wantLocal)
	}
	if !slices.Equal(got.RemoteOnly, wantRemote) {
		t.Errorf("RemoteOnly = %v, want %v", got.RemoteOnly, wantRemote)
	}
	if !slices.Equal(got.Differ, wantDiffer) {
		t.Errorf("Differ = %v, want %v", got.Differ, wantDiffer)
	}
}

func previewChanges(t *testing.T, listed []host.FileChange, onStat func(string) (domain.FileStat, error), heads []ports.Head) Preview {
	t.Helper()
	next := host.FileChangeCursor{FeedID: "feed-1", Seq: 1}
	files := &stubFiles{onStat: onStat, onList: func(call int, _ host.FileChangeQuery) (host.FileChangePage, error) {
		if call == 1 {
			return host.FileChangePage{Next: next}, nil
		}
		return host.FileChangePage{Changes: listed, Next: next}, nil
	}}
	got, err := NewPreviewConnect(Deps{Heads: stubHeads{heads: heads}, Host: stubHost{files: files}}).Execute(
		t.Context(), Input{VaultID: "v1", RemoteID: "r1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPreviewConnect_ReadsHashesMissingFromTheFileChangeFeed(t *testing.T) {
	hashes := map[string]string{"Shopping list.md": "h-milk", "Plan.md": "h-tea"}
	readStat := func(path string) (domain.FileStat, error) {
		return domain.FileStat{Path: path, Hash: hashes[path]}, nil
	}

	got := previewChanges(t, []host.FileChange{{Path: "Shopping list.md"}, {Path: "Plan.md"}}, readStat,
		[]ports.Head{{Path: "Shopping list.md", Hash: "h-milk"}, {Path: "Plan.md", Hash: "h-eggs"}})

	if !slices.Equal(got.Same, []string{"Shopping list.md"}) || !slices.Equal(got.Differ, []string{"Plan.md"}) {
		t.Errorf("preview = %+v, want Shopping list.md the same and Plan.md different", got)
	}
}

func TestPreviewConnect_TreatsANoteRemovedAfterEnumerationAsRemoteOnly(t *testing.T) {
	readStat := func(string) (domain.FileStat, error) { return domain.FileStat{}, host.ErrNotExist }

	got := previewChanges(t, []host.FileChange{{Path: "Plan.md"}}, readStat, []ports.Head{{Path: "Plan.md", Hash: "h-eggs"}})

	if !slices.Equal(got.RemoteOnly, []string{"Plan.md"}) || len(got.Same)+len(got.LocalOnly)+len(got.Differ) != 0 {
		t.Errorf("preview = %+v, want the note only on the server", got)
	}
}

func TestPreviewConnect_MatchesPathsThatDifferInUnicodeCompositionOnly(t *testing.T) {
	const decomposed, composed = "Cafe\u0301.md", "Caf\u00e9.md"

	got := previewChanges(t, []host.FileChange{{Path: decomposed, Hash: "h-latte"}}, nil, []ports.Head{{Path: composed, Hash: "h-latte"}})

	if !slices.Equal(got.Same, []string{decomposed}) || len(got.LocalOnly)+len(got.RemoteOnly)+len(got.Differ) != 0 {
		t.Errorf("preview = %+v, want the two spellings as one equal note", got)
	}
}

func TestPreviewConnect_PropagatesErrors(t *testing.T) {
	errHeads := errors.New("heads failed")
	errHeadFeed := errors.New("initial feed failed")
	errPageFeed := errors.New("page feed failed")
	errStat := errors.New("stat failed")

	t.Run("ListHeads error", func(t *testing.T) {
		_, err := NewPreviewConnect(Deps{
			Heads: stubHeads{err: errHeads},
			Host:  stubHost{files: &stubFiles{}},
		}).Execute(t.Context(), Input{VaultID: "v1", RemoteID: "r1"})
		if !errors.Is(err, errHeads) {
			t.Errorf("error = %v, want %v", err, errHeads)
		}
	})

	t.Run("initial ListFileChanges error", func(t *testing.T) {
		files := &stubFiles{
			onList: func(int, host.FileChangeQuery) (host.FileChangePage, error) {
				return host.FileChangePage{}, errHeadFeed
			},
		}
		_, err := NewPreviewConnect(Deps{
			Heads: stubHeads{},
			Host:  stubHost{files: files},
		}).Execute(t.Context(), Input{VaultID: "v1", RemoteID: "r1"})
		if !errors.Is(err, errHeadFeed) {
			t.Errorf("error = %v, want %v", err, errHeadFeed)
		}
	})

	t.Run("page ListFileChanges error", func(t *testing.T) {
		files := &stubFiles{
			onList: func(call int, _ host.FileChangeQuery) (host.FileChangePage, error) {
				if call == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1"}}, nil
				}
				return host.FileChangePage{}, errPageFeed
			},
		}
		_, err := NewPreviewConnect(Deps{
			Heads: stubHeads{},
			Host:  stubHost{files: files},
		}).Execute(t.Context(), Input{VaultID: "v1", RemoteID: "r1"})
		if !errors.Is(err, errPageFeed) {
			t.Errorf("error = %v, want %v", err, errPageFeed)
		}
	})

	t.Run("feed reset", func(t *testing.T) {
		files := &stubFiles{
			onList: func(call int, _ host.FileChangeQuery) (host.FileChangePage, error) {
				if call == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1"}}, nil
				}
				return host.FileChangePage{IsReset: true}, nil
			},
		}
		_, err := NewPreviewConnect(Deps{
			Heads: stubHeads{},
			Host:  stubHost{files: files},
		}).Execute(t.Context(), Input{VaultID: "v1", RemoteID: "r1"})
		if !errors.Is(err, changes.ErrReset) {
			t.Errorf("error = %v, want %v", err, changes.ErrReset)
		}
	})

	t.Run("compareHeads StatFile error", func(t *testing.T) {
		files := &stubFiles{
			onList: func(call int, _ host.FileChangeQuery) (host.FileChangePage, error) {
				if call == 1 {
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f1"}}, nil
				}
				return host.FileChangePage{Changes: []host.FileChange{{Path: "A.md"}}}, nil
			},
			onStat: func(string) (domain.FileStat, error) {
				return domain.FileStat{}, errStat
			},
		}
		_, err := NewPreviewConnect(Deps{
			Heads: stubHeads{heads: []ports.Head{{Path: "A.md", Hash: "h1"}}},
			Host:  stubHost{files: files},
		}).Execute(t.Context(), Input{VaultID: "v1", RemoteID: "r1"})
		if !errors.Is(err, errStat) {
			t.Errorf("error = %v, want %v", err, errStat)
		}
	})
}

func TestCompareHeads_StatCases(t *testing.T) {
	errStat := errors.New("disk failure")

	for _, absentErr := range []error{host.ErrNotExist, host.ErrNotANote, host.ErrFileAbsent} {
		files := &stubFiles{
			onStat: func(string) (domain.FileStat, error) { return domain.FileStat{}, absentErr },
		}
		rel, err := compareHeads(t.Context(), files, ports.Head{Path: "A.md"}, ports.Head{Path: "A.md", Hash: "h1"})
		if err != nil || rel != note.RemoteOnly {
			t.Errorf("absentErr=%v: got (%v, %v), want (%v, nil)", absentErr, rel, err, note.RemoteOnly)
		}
	}

	t.Run("stat error returns zero relation and wrapped error", func(t *testing.T) {
		files := &stubFiles{
			onStat: func(string) (domain.FileStat, error) { return domain.FileStat{}, errStat },
		}
		rel, err := compareHeads(t.Context(), files, ports.Head{Path: "A.md"}, ports.Head{Path: "A.md", Hash: "h1"})
		if rel != 0 || !errors.Is(err, errStat) {
			t.Errorf("got (%v, %v), want (0, wrapping %v)", rel, err, errStat)
		}
	})

	t.Run("empty stat hash returns zero relation and error", func(t *testing.T) {
		files := &stubFiles{
			onStat: func(string) (domain.FileStat, error) { return domain.FileStat{Hash: ""}, nil },
		}
		rel, err := compareHeads(t.Context(), files, ports.Head{Path: "A.md"}, ports.Head{Path: "A.md", Hash: "h1"})
		if rel != 0 || err == nil {
			t.Errorf("got (%v, %v), want (0, non-nil error)", rel, err)
		}
	})
}

func TestPreviewConnect_WithFilesInTheServiceFolder(t *testing.T) {
	got := previewChanges(t, nil, nil, []ports.Head{{Path: ".numen/demo/atlas.db", Hash: "h-atlas"}})

	if len(got.RemoteOnly)+len(got.Same)+len(got.LocalOnly)+len(got.Differ) != 0 {
		t.Errorf("preview = %+v, want no note", got)
	}
}
