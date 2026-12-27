package synctest

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
)

const (
	// LinkFile, FilesFile and FeedFile are the files of the store folder of the plugin in each vault.
	LinkFile  = "link.json"
	FilesFile = "files.json"
	FeedFile  = "feed.json"

	stateKeyContext = "numen-sync/state-key/v1"
	catalogContext  = "numen-sync/catalog/v1"
)

type FileRow struct {
	FileID   json.RawMessage `json:"fileId"`
	Path     string          `json:"path"`
	BaseHash string          `json:"baseHash"`
	HeadRev  json.RawMessage `json:"headRev"`
}

func (c *Computer) Connect(t *testing.T, id domain.VaultID) {
	t.Helper()
	in := catalog.ConnectInput{VaultID: id, Mode: catalog.ModeNew, RemoteID: ""}
	if err := catalog.NewConnectVault(c.CatalogDeps()).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
}

func (c *Computer) ConnectExisting(t *testing.T, id domain.VaultID, remoteID string) {
	t.Helper()
	in := catalog.ConnectInput{VaultID: id, Mode: catalog.ModeExisting, RemoteID: remoteID}
	if err := catalog.NewConnectVault(c.CatalogDeps()).Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
}

func (c *Computer) ReadStoreFile(t *testing.T, id domain.VaultID, name string) []byte {
	t.Helper()
	raw, err := c.Host.Store(id).Read(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (c *Computer) Link(t *testing.T, id domain.VaultID) vaultlink.Link {
	t.Helper()
	var stored struct {
		Server string `json:"server"`
	}
	if err := json.Unmarshal(c.ReadStoreFile(t, id, LinkFile), &stored); err != nil {
		t.Fatal(err)
	}
	link, err := hoststore.NewLinks(hoststore.New(c.Host).WithServer(stored.Server)).ReadLink(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func (c *Computer) GetRemoteID(t *testing.T, id domain.VaultID) []byte {
	t.Helper()
	remote, err := hex.DecodeString(c.Link(t, id).RemoteVaultID)
	if err != nil {
		t.Fatal(err)
	}
	return remote
}

func (c *Computer) GetVaultKey(t *testing.T, id domain.VaultID) [32]byte {
	t.Helper()
	remote := c.GetRemoteID(t, id)
	opened, err := c.Client.OpenData(t.Context(), append([]byte(stateKeyContext), remote...), c.Link(t, id).SealedKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(opened) != 32 {
		t.Fatalf("the vault key has %d bytes, want 32", len(opened))
	}
	return [32]byte(opened)
}

// GetVault returns the synced vault the vault of this computer is connected to, with the key of each epoch this computer stored.
func (c *Computer) GetVault(t *testing.T, id domain.VaultID) transfer.Vault {
	t.Helper()
	keys, err := vaultlink.OpenKeys(t.Context(), c.Client, c.Link(t, id))
	if err != nil {
		t.Fatal(err)
	}
	vault := transfer.Vault{ID: c.GetRemoteID(t, id), Key: [32]byte(keys[0].Key), Later: nil}
	for _, one := range keys[1:] {
		vault.Later = append(vault.Later, transfer.EpochKey{Epoch: one.Epoch, Key: [32]byte(one.Key)})
	}
	return vault
}

// GetKeyOf returns the key of the synced vault for the epoch of the revision.
func (c *Computer) GetKeyOf(t *testing.T, id domain.VaultID, revision *syncv1.Revision) [32]byte {
	t.Helper()
	key, isKnown := c.GetVault(t, id).GetKey(revision.GetEpoch())
	if !isKnown {
		t.Fatalf("this computer has no key of epoch %d for the vault %s", revision.GetEpoch(), id)
	}
	return key
}

// RotateVaultKeys gives the connected vaults of this computer a key of the epoch of the account, as its next pass does.
func (c *Computer) RotateVaultKeys(t *testing.T) {
	t.Helper()
	if _, err := rotatevaultkeys.NewRotateVaultKeys(c.RotateDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (c *Computer) ReadFileRows(t *testing.T, id domain.VaultID) []FileRow {
	t.Helper()
	var parsed struct {
		Files []FileRow `json:"files"`
	}
	if err := json.Unmarshal(c.ReadStoreFile(t, id, FilesFile), &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.Files
}

func (c *Computer) GetFileRow(t *testing.T, id domain.VaultID, path string) (FileRow, bool) {
	t.Helper()
	rows := c.ReadFileRows(t, id)
	at := slices.IndexFunc(rows, func(row FileRow) bool { return row.Path == path })
	if at < 0 {
		return FileRow{}, false
	}
	return rows[at], true
}

func (c *Computer) ReadCatalog(t *testing.T) []*syncv1.CatalogEntry {
	t.Helper()
	entries, err := c.Cloud.GetCatalog(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (c *Computer) ReadChanges(t *testing.T, remoteID []byte) []*syncv1.StoredRevision {
	t.Helper()
	var all []*syncv1.StoredRevision
	var since uint64
	for {
		page, err := c.Cloud.GetChanges(t.Context(), remoteID, since, 0)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.GetChanges()...)
		if !page.GetHasMore() {
			return all
		}
		since = page.GetNextSeq()
	}
}

func (c *Computer) OpenCatalogBody(t *testing.T, entry *syncv1.CatalogEntry) vaultlink.CatalogBody {
	t.Helper()
	opened, err := c.Client.OpenData(t.Context(), GetCatalogContext(entry), entry.GetEncBody())
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(opened)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func (c *Computer) WriteNote(id domain.VaultID, path, text string) {
	c.Vaults.With(id).WriteFile(path, text)
}

func (c *Computer) ReadNote(id domain.VaultID, path string) (string, bool) {
	return c.Vaults.With(id).ReadContent(path)
}

func (c *Computer) HasItem(text string) bool {
	return slices.ContainsFunc(c.Health.List(), func(item health.Item) bool { return item.Text == text })
}

func (c *Computer) HasItemKey(key string) bool {
	return slices.ContainsFunc(c.Health.List(), func(item health.Item) bool { return item.Key == key })
}

func GetCatalogContext(entry *syncv1.CatalogEntry) []byte {
	sealedFor := append([]byte(catalogContext), entry.GetVaultId()...)
	return binary.BigEndian.AppendUint64(sealedFor, entry.GetVersion())
}
