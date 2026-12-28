package serverheads

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

type vaultPages struct {
	receivetest.Revisions
	vaultIDs [][]byte
	limits   []uint32
}

func (p *vaultPages) GetPage(ctx context.Context, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error) {
	p.vaultIDs = append(p.vaultIDs, vaultID)
	p.limits = append(p.limits, limit)
	return p.Revisions.GetPage(ctx, vaultID, since, limit)
}

type headsFixture struct {
	author   []byte
	vault    transfer.Vault
	format   *receivetest.RevisionFormat
	pages    *vaultPages
	identity *receivetest.Identity
	chain    *receivetest.Chain
}

func newHeadsFixture(t *testing.T) *headsFixture {
	t.Helper()
	person := receivetest.NewPerson(t)
	return &headsFixture{
		author: person.Device.Public().Sign,
		vault: transfer.Vault{
			ID: bytes.Repeat([]byte{0x0d}, 16), Key: [32]byte{1}, Later: []transfer.EpochKey{{Epoch: 1, Key: [32]byte{2}}},
		},
		format:   &receivetest.RevisionFormat{},
		pages:    &vaultPages{},
		identity: &receivetest.Identity{Pub: session.Identity{Chain: person.Chain.Bytes()}},
		chain:    &receivetest.Chain{Bytes: person.Chain.Bytes()},
	}
}

func (f *headsFixture) newListVaultHeads() *ListVaultHeads {
	return NewListVaultHeads(Deps{Identity: f.identity, Chain: f.chain, Revisions: f.pages, RevisionFormat: f.format, Metas: syncformat.New()})
}

func (f *headsFixture) storeNote(t *testing.T, file byte, path string, fileKey []byte, change func(*note.Revision)) *note.StoredRevision {
	t.Helper()
	rev := &note.Revision{VaultID: f.vault.ID, FileID: bytes.Repeat([]byte{file}, 16), AuthorKey: f.author, FileVersion: 1}
	change(rev)
	key, _ := f.vault.GetKey(rev.Epoch)
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, key, f.vault.ID, rev.FileID, note.Meta{
		Path: path, Size: 12, Hash: "hash of " + path, Key: fileKey, Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev.EncryptedMeta = sealed
	return f.format.Store(rev, uint64(file))
}

func createFileKey() []byte { return bytes.Repeat([]byte{0x42}, 32) }

func TestListVaultHeads_ReadsEveryPageAndReturnsTheLiveFilesByPath(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	stranger := receivetest.NewPerson(t).Device.Public().Sign
	f.pages.Pages = []note.RevisionPage{
		{
			Changes: []*note.StoredRevision{
				nil,
				{Revision: nil, Seq: 1},
				f.storeNote(t, 1, "Travel/Trip.md", createFileKey(), func(*note.Revision) {}),
				f.storeNote(t, 2, "Removed.md", createFileKey(), func(rev *note.Revision) { rev.IsDeleted = true }),
				f.storeNote(t, 3, "Unknown epoch.md", createFileKey(), func(rev *note.Revision) { rev.Epoch = 9 }),
				f.storeNote(t, 6, "Removed later.md", createFileKey(), func(*note.Revision) {}),
			},
			NextSeq: 10, HasMore: true,
		},
		{
			Changes: []*note.StoredRevision{
				f.storeNote(t, 4, "Stranger.md", createFileKey(), func(rev *note.Revision) { rev.AuthorKey = stranger }),
				f.storeNote(t, 6, "Removed later.md", createFileKey(), func(rev *note.Revision) { rev.IsDeleted, rev.FileVersion = true, 2 }),
				f.storeNote(t, 5, "Soup.md", createFileKey(), func(rev *note.Revision) { rev.Epoch = 1 }),
			},
			NextSeq: 20,
		},
	}

	heads, err := f.newListVaultHeads().Execute(t.Context(), f.vault)
	if err != nil {
		t.Fatal(err)
	}

	if len(heads) != 2 || heads[0].Path != "Soup.md" || heads[1].Path != "Travel/Trip.md" {
		t.Fatalf("heads = %+v, want Soup.md and Travel/Trip.md", heads)
	}
	if heads[0].Hash != "hash of Soup.md" || heads[1].Hash != "hash of Travel/Trip.md" {
		t.Errorf("hashes = %q and %q, want the ones of the notes", heads[0].Hash, heads[1].Hash)
	}
	if !slices.Equal(f.pages.Sinces, []uint64{0, 10}) {
		t.Errorf("the pages were read from %v, want from 0 and 10", f.pages.Sinces)
	}
	if !reflect.DeepEqual(f.pages.vaultIDs, [][]byte{f.vault.ID, f.vault.ID}) {
		t.Errorf("the pages were read of %x, want of the vault %x", f.pages.vaultIDs, f.vault.ID)
	}
	if !slices.Equal(f.pages.limits, []uint32{0, 0}) {
		t.Errorf("the limits of the pages are %v, want 0 for the size the server chooses", f.pages.limits)
	}
}

func TestListVaultHeads_SortsTheFilesByPath(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	want := []string{"Bread.md", "Eggs.md", "Milk.md", "Salt.md", "Soup.md", "Tea.md"}
	page := note.RevisionPage{NextSeq: 6}
	var file byte
	for _, path := range want {
		file++
		page.Changes = append(page.Changes, f.storeNote(t, file, path, createFileKey(), func(*note.Revision) {}))
	}
	f.pages.Pages = []note.RevisionPage{page}

	heads, err := f.newListVaultHeads().Execute(t.Context(), f.vault)
	if err != nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(heads))
	for _, head := range heads {
		paths = append(paths, head.Path)
	}
	if !slices.Equal(paths, want) {
		t.Errorf("paths = %v, want %v", paths, want)
	}
}

func TestListVaultHeads_OmitsAFileWhoseMetadataAPullRejects(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	f.pages.Pages = []note.RevisionPage{{
		Changes: []*note.StoredRevision{
			f.storeNote(t, 1, "Soup.md", createFileKey(), func(*note.Revision) {}),
			f.storeNote(t, 2, "Short key.md", createFileKey()[1:], func(*note.Revision) {}),
			f.storeNote(t, 3, "../Outside.md", createFileKey(), func(*note.Revision) {}),
		},
		NextSeq: 3,
	}}

	heads, err := f.newListVaultHeads().Execute(t.Context(), f.vault)

	if err != nil || len(heads) != 1 || heads[0].Path != "Soup.md" {
		t.Errorf("ListVaultHeads = (%+v, %v), want Soup.md only", heads, err)
	}
}

func TestListVaultHeads_ReturnsTheErrorAndNoHeads(t *testing.T) {
	t.Parallel()
	failed := errors.New("not available")
	tests := []struct {
		name      string
		change    func(f *headsFixture)
		want      error
		wantReads int
	}{
		{name: "the identity of the device", change: func(f *headsFixture) { f.identity.Err = failed }, want: failed},
		{name: "the chain of the account", change: func(f *headsFixture) { f.chain.Err = failed }, want: failed},
		{name: "a page", change: func(f *headsFixture) { f.pages.Err = failed }, want: failed, wantReads: 1},
		{name: "a page that does not advance", change: func(f *headsFixture) {
			f.pages.Pages = []note.RevisionPage{{NextSeq: 0, HasMore: true}}
		}, want: note.ErrPageStuck, wantReads: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newHeadsFixture(t)
			tt.change(f)

			heads, err := f.newListVaultHeads().Execute(t.Context(), f.vault)

			if !errors.Is(err, tt.want) || heads != nil {
				t.Errorf("ListVaultHeads = (%+v, %v), want no heads and %v", heads, err, tt.want)
			}
			if len(f.pages.Sinces) != tt.wantReads {
				t.Errorf("%d pages were read, want %d", len(f.pages.Sinces), tt.wantReads)
			}
		})
	}
}

func TestListVaultHeads_ReadsNoPageWithAChainThatIsNotValid(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	f.chain.Bytes = []byte("not a chain")

	heads, err := f.newListVaultHeads().Execute(t.Context(), f.vault)

	if err == nil || heads != nil || len(f.pages.Sinces) != 0 {
		t.Errorf("ListVaultHeads = (%+v, %v) after %d pages, want an error before the first page", heads, err, len(f.pages.Sinces))
	}
}

func TestRead_DropsTheHeadAndTheBlobOfAFileWhoseLaterRevisionDoesNotVerify(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	stranger := receivetest.NewPerson(t).Device.Public().Sign
	setBlob := func(rev *note.Revision) { rev.BlobID = []byte("blob") }
	f.pages.Pages = []note.RevisionPage{{
		Changes: []*note.StoredRevision{
			f.storeNote(t, 1, "Soup.md", createFileKey(), setBlob),
			f.storeNote(t, 2, "Trip.md", createFileKey(), setBlob),
			f.storeNote(t, 2, "Trip.md", createFileKey(), func(rev *note.Revision) { rev.AuthorKey, rev.FileVersion = stranger, 2 }),
		},
		NextSeq: 3,
	}}

	heads, err := f.newListVaultHeads().reader.Read(t.Context(), f.vault)
	if err != nil {
		t.Fatal(err)
	}

	soup := bytes.Repeat([]byte{1}, 16)
	if len(heads.ByFile) != 1 || heads.ByFile[string(soup)].Path != "Soup.md" {
		t.Errorf("heads = %+v, want the one of Soup.md only", heads.ByFile)
	}
	if len(heads.Blobs) != 1 || string(heads.Blobs[string(soup)]) != "blob" {
		t.Errorf("blobs = %q, want the one of Soup.md only", heads.Blobs)
	}
}

func TestRead_MarksALiveFileItCannotOpenAsUnreadable(t *testing.T) {
	t.Parallel()
	f := newHeadsFixture(t)
	f.pages.Pages = []note.RevisionPage{{
		Changes: []*note.StoredRevision{
			f.storeNote(t, 1, "Soup.md", createFileKey(), func(*note.Revision) {}),
			f.storeNote(t, 2, "Unknown epoch.md", createFileKey(), func(rev *note.Revision) { rev.Epoch = 9 }),
			f.storeNote(t, 3, "Removed.md", createFileKey(), func(rev *note.Revision) { rev.Epoch, rev.IsDeleted = 9, true }),
		},
		NextSeq: 3,
	}}

	heads, err := f.newListVaultHeads().reader.Read(t.Context(), f.vault)
	if err != nil {
		t.Fatal(err)
	}

	for file, want := range map[byte]bool{1: false, 2: true, 3: false} {
		head, isKnown := heads.ByFile[string(bytes.Repeat([]byte{file}, 16))]
		if !isKnown || head.IsUnreadable != want {
			t.Errorf("head of file %d = %+v (known %v), want unreadable %v", file, head, isKnown, want)
		}
	}
}
