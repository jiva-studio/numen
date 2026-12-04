package host

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// Host is the clients of the host services a plugin calls about a vault: the vaults and their index, the
// files, the notes, the links, the plugin's cache and the window. Each client calls the vault the window
// shows, or the vault With names.
type Host struct {
	Vaults *VaultClient
	Files  *FileClient
	Notes  *NoteClient
	Links  *LinkClient
	Cache  *CacheClient
	Window *WindowClient
}

// VaultClient calls VaultsService for the vaults of the installation, and HostVaultService for the
// index of a vault and the problems the checks find in it.
type VaultClient struct {
	vaults numenv1connect.HostVaultServiceClient
	list   numenv1connect.VaultsServiceClient
	vault  string
}

// FileClient calls HostFileService for the files of a vault, and HostVaultService for the lock of its
// writers and the files it lists as absent.
type FileClient struct {
	files  numenv1connect.HostFileServiceClient
	vaults numenv1connect.HostVaultServiceClient
	vault  string
}

// NoteClient calls HostNoteService for the notes of a vault: lookups, frontmatter, renames, moves and
// removals.
type NoteClient struct {
	notes numenv1connect.HostNoteServiceClient
	vault string
}

// LinkClient calls HostLinkService for the links of a vault.
type LinkClient struct {
	links numenv1connect.HostLinkServiceClient
	vault string
}

// CacheClient calls HostCacheService for the plugin's cache of a vault.
type CacheClient struct {
	cache numenv1connect.HostCacheServiceClient
	vault string
}

// WindowClient calls HostWindowService for the main window of a vault.
type WindowClient struct {
	window numenv1connect.HostWindowServiceClient
	vault  string
}

// vaultHeader names the vault a call works.
const vaultHeader = "Numen-Vault"

// GetRequestVault is the vault a request a window forwards to the plugin works, as its Numen-Vault
// header names it, and empty where the request names none.
func GetRequestVault(header http.Header) domain.VaultID {
	return domain.VaultID(header.Get(vaultHeader))
}

func request[T any](vault string, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if vault != "" {
		req.Header().Set(vaultHeader, vault)
	}
	return req
}

var (
	_ VaultSelector = (*VaultClient)(nil)
	_ VaultIndex    = (*VaultClient)(nil)
	_ FileReader    = (*FileClient)(nil)
	_ FileWriter    = (*FileClient)(nil)
	_ NoteLookup    = (*NoteClient)(nil)
	_ LinkLookup    = (*LinkClient)(nil)
	_ CacheStore    = (*CacheClient)(nil)
)

// NewHostFromEnv connects to the host the process was started for: its endpoint and the token identifying
// the plugin come from the environment. It returns hostcall.ErrNoHost where the environment names no host.
func NewHostFromEnv() (*Host, error) {
	addr, err := hostcall.ReadEnv()
	if err != nil {
		return nil, err
	}
	return NewHost(addr), nil
}

// NewHost returns the clients of the host at the endpoint.
func NewHost(endpoint hostcall.Endpoint) *Host {
	httpClient := transport.GetHTTPClient()
	options := transport.BuildOptions(endpoint)
	vaults := numenv1connect.NewHostVaultServiceClient(httpClient, endpoint.BaseURL, options...)
	files := numenv1connect.NewHostFileServiceClient(httpClient, endpoint.BaseURL, options...)
	return &Host{
		Vaults: &VaultClient{
			vaults: vaults,
			list:   numenv1connect.NewVaultsServiceClient(httpClient, endpoint.BaseURL, options...),
		},
		Files:  &FileClient{files: files, vaults: vaults},
		Notes:  &NoteClient{notes: numenv1connect.NewHostNoteServiceClient(httpClient, endpoint.BaseURL, options...)},
		Links:  &LinkClient{links: numenv1connect.NewHostLinkServiceClient(httpClient, endpoint.BaseURL, options...)},
		Cache:  &CacheClient{cache: numenv1connect.NewHostCacheServiceClient(httpClient, endpoint.BaseURL, options...)},
		Window: &WindowClient{window: numenv1connect.NewHostWindowServiceClient(httpClient, endpoint.BaseURL, options...)},
	}
}

// With returns the clients for the vault with the given identity, used as the shown vault is. A call on
// them returns ErrUnknownVault when the installation has no such vault.
func (h *Host) With(id domain.VaultID) *Host {
	return &Host{
		Vaults: h.Vaults.With(id), Files: h.Files.With(id), Notes: h.Notes.With(id),
		Links: h.Links.With(id), Cache: h.Cache.With(id), Window: h.Window.With(id),
	}
}

// With returns the client for the vault with the given identity.
func (c *VaultClient) With(id domain.VaultID) *VaultClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

// With returns the client for the vault with the given identity.
func (c *FileClient) With(id domain.VaultID) *FileClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

// With returns the client for the vault with the given identity.
func (c *NoteClient) With(id domain.VaultID) *NoteClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

// With returns the client for the vault with the given identity.
func (c *LinkClient) With(id domain.VaultID) *LinkClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

// With returns the client for the vault with the given identity.
func (c *CacheClient) With(id domain.VaultID) *CacheClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

// With returns the client for the vault with the given identity.
func (c *WindowClient) With(id domain.VaultID) *WindowClient {
	linked := *c
	linked.vault = string(id)
	return &linked
}

func readError(err error) error {
	if connect.CodeOf(err) == connect.CodeNotFound {
		return ErrUnknownVault
	}
	return err
}

func getHostVaultErrors() map[v1.ErrorCode]error {
	return map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_NO_VAULT:       ErrNoVault,
		v1.ErrorCode_ERROR_CODE_NOT_FOUND:      ErrNotExist,
		v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT:  ErrOutside,
		v1.ErrorCode_ERROR_CODE_CONFLICT:       ErrStale,
		v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS: ErrAlreadyExists,
		v1.ErrorCode_ERROR_CODE_LOCKED:         ErrLockedByAnother,
		v1.ErrorCode_ERROR_CODE_READ_ONLY:      ErrReadOnly,
		v1.ErrorCode_ERROR_CODE_NOT_A_NOTE:     ErrNotANote,
		v1.ErrorCode_ERROR_CODE_IS_FOLDER:      ErrIsFolder,
		v1.ErrorCode_ERROR_CODE_INVALID_NAME:   domain.ErrInvalidName,
		v1.ErrorCode_ERROR_CODE_NOT_TEXT:       ErrNotText,
		v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED:  ErrNotAttempted,
		v1.ErrorCode_ERROR_CODE_HASH_MISMATCH:  ErrHashMismatch,
		v1.ErrorCode_ERROR_CODE_INVALID_RANGE:  ErrInvalidRange,
		v1.ErrorCode_ERROR_CODE_FILE_ABSENT:    ErrFileAbsent,
		v1.ErrorCode_ERROR_CODE_FILE_PRESENT:   ErrFilePresent,
		v1.ErrorCode_ERROR_CODE_CHANGED:        ErrChanged,
	}
}

func fail(code v1.ErrorCode) error {
	if code == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil
	}
	if err, isKnown := getHostVaultErrors()[code]; isKnown {
		return err
	}
	return fmt.Errorf("the host returned the error code %s", code)
}

func readFileStat(f *v1.FileStat) domain.FileStat {
	if f == nil {
		return domain.FileStat{}
	}
	return domain.FileStat{
		Path: f.GetPath(), Kind: readKind(f), Size: f.GetSize(), ModTime: time.Unix(0, f.GetMtime()),
		Hash: f.GetHash(), Version: f.GetVersion(),
	}
}

func readKind(f *v1.FileStat) domain.SourceKind {
	switch {
	case f.GetIsNote():
		return domain.KindNote
	case f.GetPath() == "":
		return ""
	default:
		return domain.KindFile
	}
}

func writeFileStat(f domain.FileStat) *v1.FileStat {
	if f.IsZero() {
		return nil
	}
	return &v1.FileStat{
		Path: f.Path, Size: f.Size, Mtime: f.ModTime.UnixNano(), IsNote: f.Kind == domain.KindNote,
		Hash: f.Hash, Version: f.Version,
	}
}

func readLink(l *v1.HostLink) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link: domain.Link{
			Target: domain.Address{Scheme: l.GetTargetScheme(), Value: l.GetTargetValue()},
			Role:   readRole(l.GetRole()),
			Type:   l.GetLinkType(),
			Why:    l.GetNote(),
			Label:  l.GetLabel(),
			Marker: readMarker(l.GetMarker()),
		},
		From:        l.GetFrom(),
		To:          l.GetTo(),
		ToVault:     domain.VaultID(l.GetToVault()),
		IsAmbiguous: l.GetIsAmbiguous(),
	}
}

func readLinks(links []*v1.HostLink) []domain.ResolvedLink {
	out := make([]domain.ResolvedLink, 0, len(links))
	for _, one := range links {
		out = append(out, readLink(one))
	}
	return out
}

func (c *VaultClient) GetVault(ctx context.Context) (domain.Vault, error) {
	res, err := c.vaults.GetHostVault(ctx, request(c.vault, &v1.GetHostVaultRequest{}))
	if err != nil {
		return domain.Vault{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.Vault{}, err
	}
	return domain.Vault{ID: domain.VaultID(res.Msg.GetId()), Name: res.Msg.GetName(), Path: res.Msg.GetPath()}, nil
}

func (c *FileClient) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	res, err := c.files.StatFile(ctx, request(c.vault, &v1.StatFileRequest{Path: path}))
	if err != nil {
		return domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.FileStat{}, err
	}
	return readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	res, err := c.files.ReadFile(ctx, request(c.vault, &v1.ReadFileRequest{Path: path}))
	if err != nil {
		return nil, domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, domain.FileStat{}, err
	}
	return res.Msg.GetContent(), readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) ReadRange(ctx context.Context, path string, start, length int) (FileRange, error) {
	size := int64(length)
	res, err := c.files.ReadFile(ctx, request(c.vault, &v1.ReadFileRequest{Path: path, Start: int64(start), Length: &size}))
	if err != nil {
		return FileRange{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return FileRange{}, err
	}
	return FileRange{Text: string(res.Msg.GetContent()), Start: int(res.Msg.GetStart()), Stat: readFileStat(res.Msg.GetStat())}, nil
}

func (c *FileClient) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	res, err := c.files.WriteFile(ctx, request(c.vault, &v1.WriteFileRequest{
		Path: path, Content: content, Baseline: writeFileStat(baseline),
	}))
	if err != nil {
		return domain.FileStat{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return domain.FileStat{}, err
	}
	return readFileStat(res.Msg.GetStat()), nil
}

func (c *FileClient) Create(ctx context.Context, path string, content []byte) error {
	res, err := c.files.CreateFile(ctx, request(c.vault, &v1.CreateFileRequest{Path: path, Content: content}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}

func (c *FileClient) Lock(ctx context.Context) (func() error, error) {
	res, err := c.vaults.LockVault(ctx, request(c.vault, &v1.LockVaultRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	lock := res.Msg.GetLock()
	return func() error {
		if _, err := c.vaults.UnlockVault(context.WithoutCancel(ctx), request(c.vault, &v1.UnlockVaultRequest{Lock: lock})); err != nil {
			return fmt.Errorf("release vault lock: %w", err)
		}
		return nil
	}, nil
}

func (c *FileClient) Scan(ctx context.Context, paths []string) error {
	res, err := c.files.ScanFiles(ctx, request(c.vault, &v1.ScanFilesRequest{Paths: paths}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}

func (c *NoteClient) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	res, err := c.notes.ListNoteRefs(ctx, request(c.vault, &v1.ListNoteRefsRequest{Paths: paths}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.NoteRef, len(res.Msg.GetNotes()))
	for _, one := range res.Msg.GetNotes() {
		out[one.GetPath()] = domain.NoteRef{Path: one.GetPath(), Title: one.GetTitle(), ID: one.GetIdentifier()}
	}
	return out, nil
}

func (c *NoteClient) GetTypes(ctx context.Context, paths []string) (map[string]domain.NoteType, error) {
	res, err := c.notes.ListNoteTypes(ctx, request(c.vault, &v1.ListNoteTypesRequest{Paths: paths}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.NoteType, len(res.Msg.GetTypes()))
	for path, noteType := range res.Msg.GetTypes() {
		out[path] = domain.NoteType(noteType)
	}
	return out, nil
}

func (c *NoteClient) ListNamedPaths(ctx context.Context, name string) ([]string, error) {
	res, err := c.notes.ListNamedPaths(ctx, request(c.vault, &v1.ListNamedPathsRequest{Name: name}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return res.Msg.GetPaths(), nil
}

func (c *NoteClient) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	res, err := c.notes.ListPathsOfType(ctx, request(c.vault, &v1.ListPathsOfTypeRequest{Type: string(noteType)}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return res.Msg.GetPaths(), nil
}

func (c *LinkClient) ListLinks(ctx context.Context, from string) ([]domain.ResolvedLink, error) {
	res, err := c.links.ListLinks(ctx, request(c.vault, &v1.ListLinksRequest{Path: from}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return readLinks(res.Msg.GetLinks()), nil
}

func (c *LinkClient) ListBacklinks(ctx context.Context, to string) ([]domain.ResolvedLink, error) {
	res, err := c.links.ListBacklinks(ctx, request(c.vault, &v1.HostLinkServiceListBacklinksRequest{Path: to}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	return readLinks(res.Msg.GetLinks()), nil
}

func (c *LinkClient) ResolveLinks(ctx context.Context, from string, targets []string) (map[string]domain.ResolvedLink, error) {
	res, err := c.links.ResolveLinks(ctx, request(c.vault, &v1.ResolveLinksRequest{Path: from, Addresses: targets}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make(map[string]domain.ResolvedLink, len(res.Msg.GetLinks()))
	for key, one := range res.Msg.GetLinks() {
		out[key] = readLink(one)
	}
	return out, nil
}

func (c *VaultClient) ListParseProblems(ctx context.Context) ([]domain.VaultProblem, error) {
	res, err := c.vaults.ListParseProblems(ctx, request(c.vault, &v1.ListParseProblemsRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, err
	}
	out := make([]domain.VaultProblem, 0, len(res.Msg.GetProblems()))
	for _, one := range res.Msg.GetProblems() {
		out = append(out, domain.VaultProblem{Path: one.GetPath(), Kind: domain.CheckParse, Detail: one.GetDetail()})
	}
	return out, nil
}

func (c *CacheClient) ReadCache(ctx context.Context, name string) ([]byte, bool, error) {
	res, err := c.cache.ReadCache(ctx, request(c.vault, &v1.ReadCacheRequest{Name: name}))
	if err != nil {
		return nil, false, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return nil, false, err
	}
	return res.Msg.GetContent(), res.Msg.GetIsFound(), nil
}

func (c *CacheClient) WriteCache(ctx context.Context, name string, content []byte) error {
	res, err := c.cache.WriteCache(ctx, request(c.vault, &v1.WriteCacheRequest{Name: name, Content: content}))
	if err != nil {
		return readError(err)
	}
	return fail(res.Msg.GetError())
}

func (c *VaultClient) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	res, err := c.list.ListVaults(ctx, request(c.vault, &v1.ListVaultsRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	out := make([]domain.Vault, 0, len(res.Msg.GetVaults()))
	for _, one := range res.Msg.GetVaults() {
		out = append(out, domain.Vault{ID: domain.VaultID(one.GetId()), Name: one.GetName(), Path: one.GetPath()})
	}
	return out, nil
}

func (c *VaultClient) EnsureIndexed(ctx context.Context) (IndexState, error) {
	res, err := c.vaults.IndexVault(ctx, request(c.vault, &v1.IndexVaultRequest{}))
	if err != nil {
		return IndexState{}, readError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return IndexState{}, err
	}
	out := IndexState{Reason: res.Msg.GetReason()}
	switch res.Msg.GetState() {
	case v1.HostIndexState_HOST_INDEX_STATE_INDEXED:
		out.Status = Indexed
	case v1.HostIndexState_HOST_INDEX_STATE_INDEXING:
		out.Status = Indexing
	case v1.HostIndexState_HOST_INDEX_STATE_FAILED:
		out.Status = IndexFailed
	case v1.HostIndexState_HOST_INDEX_STATE_UNSPECIFIED:
	}
	return out, nil
}

func (c *VaultClient) WatchIndexChanges(ctx context.Context) (<-chan Move, error) {
	stream, err := c.vaults.WatchIndexChanges(ctx, request(c.vault, &v1.WatchIndexChangesRequest{}))
	if err != nil {
		return nil, readError(err)
	}
	if !stream.Receive() {
		closeErr := stream.Close()
		if err := stream.Err(); err != nil {
			return nil, errors.Join(readError(err), closeErr)
		}
		return nil, errors.Join(fmt.Errorf("host: the watch ended before it began"), closeErr)
	}
	moves := make(chan Move)
	go followStream(ctx, stream, moves, func(*v1.WatchIndexChangesResponse) Move { return Move{Err: nil} },
		func(err error) Move { return Move{Err: err} })
	return moves, nil
}
