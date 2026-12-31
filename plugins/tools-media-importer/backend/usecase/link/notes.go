package link

import (
	"context"
	"errors"
	pathpkg "path"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/ulid"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

// Notes reads, finds and creates the link notes of the vaults.
type Notes struct {
	pluginID   string
	getVault   func(domain.VaultID) Vault
	getStore   func(domain.VaultID) Folder
	entropy    ports.Entropy
	clock      Clock
	getFetcher func() ports.Fetcher
	work       *Background
	pages      PlayerPages
}

// NewNotes returns the link notes of the host. fetcher names a note after the title of its page, and pages
// renders the page of a video link; Close of work ends a title fetch that runs.
func NewNotes(h Host, work *Background, fetcher func() ports.Fetcher, pages PlayerPages) *Notes {
	return &Notes{
		pluginID: h.PluginID, getVault: h.GetVault, getStore: h.Store, entropy: h.Entropy, clock: h.Clock,
		getFetcher: fetcher, work: work, pages: pages,
	}
}

// Read is the link at a path of the vault the host shows.
func (n *Notes) Read(ctx context.Context, path string) (Link, error) {
	return readLink(ctx, n.getVault("").Files, path)
}

// Create creates the link note of an address in a folder of a vault, named by the address. An empty
// vault ID means the vault the host shows.
func (n *Notes) Create(ctx context.Context, vault domain.VaultID, folder, raw string) (Link, error) {
	parsed, err := address.Parse(raw)
	if err != nil {
		return Link{}, err
	}
	name, _, err := domain.CreateFilename(string(parsed))
	// gomutants:disable-next-line BRANCH_IF reason="domain.Filename cannot fail on a validated http or https URL"
	if err != nil {
		return Link{}, err
	}
	return n.createNoteAs(ctx, vault, folder, parsed, name, "")
}

func (n *Notes) createNoteAs(ctx context.Context, vault domain.VaultID, folder string, parsed address.URL, name, title string) (Link, error) {
	identifier, err := ulid.NewGenerator(newEntropyReader(n.entropy)).NewID(n.clock.Now())
	// gomutants:disable-next-line BRANCH_IF reason="The entropy of the machine does not fail in ulid generation"
	if err != nil {
		return Link{}, err
	}
	doc, err := markdown.Open(markdown.Create(identifier, ""))
	// gomutants:disable-next-line BRANCH_IF reason="markdown.Create output is always valid for markdown.Open"
	if err != nil {
		return Link{}, err
	}
	// gomutants:disable-next-line BRANCH_IF reason="SetScalar on valid frontmatter keys of a new document cannot fail"
	if err := errors.Join(doc.Frontmatter().SetScalar(typeKey, string(NoteType)), doc.Frontmatter().SetScalar(urlKey, string(parsed))); err != nil {
		return Link{}, err
	}
	if title != "" {
		// gomutants:disable-next-line BRANCH_IF reason="The title is a string written to a new unanchored mapping."
		if err := doc.Frontmatter().SetTitle(title); err != nil {
			return Link{}, err
		}
	}
	target, store := n.getVault(vault), n.getStore(vault)
	path := pathpkg.Join(folder, name+domain.NoteExtension)
	key := getKey(parsed)
	if page, ok, err := writePage(ctx, n.pages, store.Writer, key, parsed); err != nil {
		return Link{}, err
	} else if ok {
		// gomutants:disable-next-line BRANCH_IF reason="SetScalar on a valid frontmatter key of a new document cannot fail"
		if err := doc.Frontmatter().SetScalar(pageKey, getAddress(n.pluginID, page)); err != nil {
			return Link{}, err
		}
	}
	content := doc.Bytes()
	if err := target.Writer.Create(ctx, path, content); err != nil {
		return Link{}, err
	}
	// The index takes the note in at once, so a lookup by type finds it before the watch reports it.
	if err := target.Files.Scan(ctx, []string{path}); err != nil {
		return Link{}, err
	}
	return newLinkIn(ctx, target.Files, path, parsed, content)
}

// FindOrCreate returns the link note of the address in a vault, wherever it is, and true; it calls
// Create where the vault has none. Where a file other than the link note of the address is at the
// path of the note, the error names the path, and the file is unchanged.
func (n *Notes) FindOrCreate(ctx context.Context, vault domain.VaultID, folder, raw string) (Link, bool, error) {
	return n.findOrCreate(ctx, vault, folder, raw, nil)
}

func (n *Notes) findOrCreateTitled(ctx context.Context, folder, raw string) (Link, bool, error) {
	// The empty vault is the vault the host shows; a new note is named after the title of its page.
	return n.findOrCreate(ctx, "", folder, raw, n.getPageTitle)
}

func (n *Notes) findOrCreate(ctx context.Context, vault domain.VaultID, folder, raw string, getTitle func(context.Context, address.URL) string) (Link, bool, error) {
	parsed, err := address.Parse(raw)
	if err != nil {
		return Link{}, false, err
	}
	if found, isFound, err := findByAddress(ctx, n.getVault(vault).Files, parsed); err != nil || isFound {
		return found, isFound, err
	}
	if getTitle != nil {
		made, err := n.createTitledNote(ctx, vault, folder, parsed, getTitle(ctx, parsed))
		return made, false, err
	}
	made, err := n.Create(ctx, vault, folder, raw)
	if !errors.Is(err, host.ErrAlreadyExists) {
		return made, false, err
	}
	name, _, err := domain.CreateFilename(string(parsed))
	// gomutants:disable-next-line BRANCH_IF reason="Create named the same address before it opened the file"
	if err != nil {
		return Link{}, false, err
	}
	path := pathpkg.Join(folder, name+domain.NoteExtension)
	found, err := readLink(ctx, n.getVault(vault).Files, path)
	if err != nil && !errors.Is(err, ErrNotALink) {
		return Link{}, false, err
	}
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="A failed read gives an empty address. The parsed address is nonempty."
	if err != nil || found.Address != parsed {
		return Link{}, false, &PathTakenError{Path: path, Address: parsed}
	}
	return found, true, nil
}

func findByAddress(ctx context.Context, vault Files, parsed address.URL) (Link, bool, error) {
	paths, err := vault.ListPathsOfType(ctx, NoteType)
	if err != nil {
		return Link{}, false, err
	}
	for _, path := range paths {
		found, err := readLink(ctx, vault, path)
		if errors.Is(err, ErrNotALink) || errors.Is(err, host.ErrNotExist) {
			continue
		}
		if err != nil {
			return Link{}, false, err
		}
		if found.Address == parsed {
			return found, true, nil
		}
	}
	return Link{}, false, nil
}
