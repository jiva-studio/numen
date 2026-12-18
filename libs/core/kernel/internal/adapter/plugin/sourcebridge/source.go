package sourcebridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Plugins finds the plugin of the search source and watches its configuration.
type Plugins interface {
	ResolveCapability(capability string) (manifest.DiscoveredPlugin, error)
	ConfigWatcher
}

// WatchedPlugins are the Plugins of a source that follows its plugin being switched on and off: they also list
// the plugins switched off, in the order of their ids.
type WatchedPlugins interface {
	Plugins
	ListPlugins() []manifest.DiscoveredPlugin
}

// description is what one read of the source answers: its description, and the floor hint, which is no part
// of it.
type description struct {
	source    searchsource.Description
	floorHint float64
}

// Source is the search source plugin seen as a searchsourceport.Source. It holds the plugin only for the
// length of each call, so the plugin stops once it has been idle for its limit.
type Source struct {
	service bridge.Service[numenv1connect.SearchSourceServiceClient]
	plugins Plugins
	kept    *Descriptions
	current atomic.Pointer[description]
	retry   *retry

	announceMu sync.Mutex
	changeMu   sync.Mutex
	announced  searchsource.Description
	listeners  []func()
	readsMu    sync.Mutex
	reads      readReports
	stopWatch  func()
}

// Open finds the plugin that declares the search source capability and takes its description from kept, or
// starts the plugin to read it where kept has none for the configuration the plugin has now. A plugin whose
// settings do not let it describe a source fails with the sentence the plugin gives. A nil kept reads the
// plugin every time.
func Open(ctx context.Context, activator bridge.Activator, plugins Plugins, kept *Descriptions) (*Source, error) {
	b, readErr, err := open(ctx, activator, plugins, kept)
	if err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	b.stopWatch = plugins.WatchPluginConfig(b.service.PluginID, b.announceDescriptionChange)
	return b, nil
}

// OpenWatching opens the source as Open does, and also when it cannot describe itself yet. onReadError
// receives the outcome of the first read and of every read that follows a change of the configuration of the
// plugin. A source whose first read fails has the zero description until a later read succeeds, and that read
// announces the change; a use of the source after a failed read reads it again. A plugin whose settings do not
// allow a source answers failed_precondition with a sentence a person reads, and onReadError receives that
// sentence. A plugin that declares the source and is switched off opens with the zero description, which it
// keeps while it is off; switched on, it is read and the change announced. It fails only when no plugin
// declares the source, or the plugin cannot be started.
func OpenWatching(
	ctx context.Context, activator bridge.Activator, plugins WatchedPlugins, kept *Descriptions, handleReadError func(error),
) (*Source, error) {
	b, readErr, err := open(ctx, activator, plugins, kept)
	if off, isOff := findSwitchedOff(plugins, err); isOff {
		b, readErr, err = newSource(activator, plugins, kept, off), nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.setReadErrorHandler(handleReadError)
	b.stopWatch = plugins.WatchPluginConfig(b.service.PluginID, b.announceDescriptionChange)
	b.reportReadError(readErr)
	return b, nil
}

func newSource(activator bridge.Activator, plugins Plugins, kept *Descriptions, pluginID string) *Source {
	return &Source{
		service: bridge.Service[numenv1connect.SearchSourceServiceClient]{Host: activator, PluginID: pluginID, NewClient: numenv1connect.NewSearchSourceServiceClient},
		plugins: plugins,
		kept:    kept,
		retry:   newRetry(),
	}
}

func open(
	ctx context.Context, activator bridge.Activator, plugins Plugins, kept *Descriptions,
) (b *Source, readErr, err error) {
	plugin, err := plugins.ResolveCapability(bridge.CapabilitySearchSource)
	if err != nil {
		return nil, nil, err
	}
	pluginID := plugin.Manifest.ID
	b = newSource(activator, plugins, kept, pluginID)
	if read, isKept := kept.get(pluginID); isKept {
		b.current.Store(&read)
		b.announced = read.source
		return b, nil, nil
	}

	openCtx := ctx
	if _, hasCaller := plugindomain.GetCaller(ctx); !hasCaller {
		openCtx = plugindomain.WithBackground(ctx, plugindomain.WhoSearch)
	}
	client, call, err := b.service.OpenForQuestion(openCtx, "describe search source")
	if err != nil {
		return nil, nil, err
	}
	read, err := readDescription(ctx, client)
	if err != nil {
		return b, errors.Join(readFailure(pluginID, err), call.Close()), nil
	}
	kept.put(pluginID, read)
	b.current.Store(&read)
	b.announced = read.source
	return b, call.Close(), nil
}

func readDescription(ctx context.Context, client numenv1connect.SearchSourceServiceClient) (description, error) {
	describeCtx, cancel := context.WithTimeout(ctx, transport.ModelInfoTimeout)
	defer cancel()
	resp, err := client.DescribeSearchSource(describeCtx, connect.NewRequest(&v1.DescribeSearchSourceRequest{}))
	if err != nil {
		return description{}, err
	}
	concurrency := 1
	if resp.Msg.GetConcurrency() > 0 {
		concurrency = int(resp.Msg.GetConcurrency())
	}
	return description{
		source: searchsource.Description{
			Name:          resp.Msg.GetName(),
			SourceRecipe:  resp.Msg.GetRecipe(),
			Width:         int(resp.Msg.GetWidth()),
			ChunkTokens:   int(max(resp.Msg.GetChunkTokens(), 0)),
			MinTextLength: int(max(resp.Msg.GetMinTextLength(), 0)),
			Concurrency:   concurrency,
		},
		floorHint: max(resp.Msg.GetFloorHint(), 0),
	}, nil
}

func readFailure(pluginID string, err error) error {
	var failure *connect.Error
	if errors.As(err, &failure) && failure.Code() == connect.CodeFailedPrecondition {
		return errors.New(failure.Message())
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("the search source %s did not answer", pluginID)
	}
	return transport.ReadRPCError("describe search source "+pluginID, err)
}

// Describe returns the description of the search source as last read: on open, or kept from a read under the
// same configuration, and after each change of the configuration of the plugin, which is when it changes.
func (b *Source) Describe() searchsource.Description {
	b.retry.runIfDue(b.readAndAnnounce)
	return b.getCurrent().source
}

func (b *Source) getCurrent() description {
	if read := b.current.Load(); read != nil {
		return *read
	}
	return description{}
}

// GetFloorHint returns the starting floor the plugin reported on the last read, and zero where it reported none.
func (b *Source) GetFloorHint(_ context.Context) float64 {
	return b.getCurrent().floorHint
}

// IndexTexts hands the texts to the plugin and decodes the vectors it answers. A plugin that refuses to index
// until a time fails with a *searchsource.PauseError.
func (b *Source) IndexTexts(ctx context.Context, place searchsource.Place, texts []searchsource.Text) (vectors [][]float32, err error) {
	if len(texts) == 0 {
		return nil, nil
	}
	indexed := make([]*v1.IndexedText, len(texts))
	for i, one := range texts {
		indexed[i] = &v1.IndexedText{ChunkId: string(one.ChunkID), Path: one.Path, VersionId: one.VersionID, Text: one.Text}
	}
	client, call, err := b.service.Open(ctx, "index notes for search by meaning")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, call.Close()) }()

	resp, err := client.IndexTexts(ctx, connect.NewRequest(&v1.IndexTextsRequest{Place: writePlace(place), Texts: indexed}))
	if err != nil {
		return nil, transport.ReadRPCError("index texts rpc", err)
	}
	if pause := resp.Msg.GetPause(); pause != nil {
		return nil, &searchsource.PauseError{Until: time.UnixMilli(pause.GetUntilUnixMs())}
	}
	return readVectors(resp.Msg.GetVectors()), nil
}

// SearchChunks asks the plugin for the chunks of the place that answer the query.
func (b *Source) SearchChunks(ctx context.Context, place searchsource.Place, q searchsource.Query) (matches []searchsource.Match, err error) {
	kinds := make([]string, len(q.Kinds))
	for i, kind := range q.Kinds {
		kinds[i] = string(kind)
	}
	client, call, err := b.service.Open(ctx, "search by meaning")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, call.Close()) }()

	resp, err := client.SearchChunks(ctx, connect.NewRequest(&v1.SearchSourceServiceSearchChunksRequest{
		Place: writePlace(place), Query: q.Text, Limit: int32(min(max(q.Limit, 0), 1<<20)), Kinds: kinds, PathPrefix: q.PathPrefix, Floor: q.Floor,
	}))
	if err != nil {
		return nil, transport.ReadRPCError("search passages rpc", err)
	}
	matches = make([]searchsource.Match, len(resp.Msg.GetMatches()))
	for i, one := range resp.Msg.GetMatches() {
		matches[i] = searchsource.Match{ChunkID: domain.ChunkID(one.GetChunkId()), Score: one.GetScore()}
	}
	return matches, nil
}

// EmbedQueries asks the plugin for the vectors of the queries.
func (b *Source) EmbedQueries(ctx context.Context, queries []string) (vectors [][]float32, err error) {
	if len(queries) == 0 {
		return nil, nil
	}
	client, call, err := b.service.Open(ctx, "search by meaning")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, call.Close()) }()

	resp, err := client.EmbedQueries(ctx, connect.NewRequest(&v1.EmbedQueriesRequest{Queries: queries}))
	if err != nil {
		return nil, transport.ReadRPCError("embed queries rpc", err)
	}
	return readVectors(resp.Msg.GetVectors()), nil
}

func writePlace(place searchsource.Place) *v1.SearchPlace {
	return &v1.SearchPlace{VaultId: string(place.VaultID), Recipe: place.Recipe}
}

func readVectors(protoVectors []*v1.FloatVector) [][]float32 {
	vectors := make([][]float32, len(protoVectors))
	for i, pv := range protoVectors {
		vectors[i] = pv.GetValues()
	}
	return vectors
}

// Close stops following the configuration of the plugin, ends a read of the description that runs in the background
// and waits for a read again after a failed one to return.
func (b *Source) Close() error {
	b.stopWatch()
	b.retry.stop()
	return nil
}

// WatchDescription registers fn to run when the plugin reports a description unlike the last one
// announced: another recipe, width, shortest text, chunk size or concurrency. The plugin is read after a change of
// its own configuration, so a setting of another plugin never runs fn.
func (b *Source) WatchDescription(fn func()) {
	b.changeMu.Lock()
	defer b.changeMu.Unlock()
	b.listeners = append(b.listeners, fn)
}

// SetDescriptionReadErrorHandler registers fn to receive the outcome of a read of the description that follows a
// configuration of the plugin: the error of a read that fails, and nil for a read that succeeds. A configuration
// given after a failed read passes nil at once, as the error may no longer hold. After a
// failed read the description and the listeners stay as they were, and the next read that succeeds
// announces the change.
func (b *Source) SetDescriptionReadErrorHandler(fn func(error)) {
	b.setReadErrorHandler(fn)
}

func (b *Source) setReadErrorHandler(fn func(error)) {
	b.readsMu.Lock()
	defer b.readsMu.Unlock()
	b.reads.handle = fn
}

func (b *Source) reportReadError(err error) {
	b.retry.record(err)
	b.readsMu.Lock()
	defer b.readsMu.Unlock()
	b.reads.last = readOutcome{err: err, isRead: true}
	if b.reads.handle != nil {
		b.reads.handle(err)
	}
}

func (b *Source) forgetReadError() {
	b.readsMu.Lock()
	defer b.readsMu.Unlock()
	if b.reads.last.err == nil {
		return
	}
	b.reads.last = readOutcome{}
	if b.reads.handle != nil {
		b.reads.handle(nil)
	}
}

// PluginID is the plugin that provides the capability, as resolved when the source was opened.
func (b *Source) PluginID() string { return b.service.PluginID }

// WatchReadError registers fn as SetDescriptionReadErrorHandler does, and passes it the outcome of the last read
// at once, so that no outcome is lost between the open of the source and the registration.
func (b *Source) WatchReadError(fn func(error)) {
	b.readsMu.Lock()
	defer b.readsMu.Unlock()
	b.reads.handle = fn
	if b.reads.last.isRead {
		fn(b.reads.last.err)
	}
}

// readReports is the handler of the outcomes of the reads of the description and the last outcome.
type readReports struct {
	handle func(error)
	last   readOutcome
}

type readOutcome struct {
	err    error
	isRead bool
}

func (b *Source) announceDescriptionChange() {
	b.announceMu.Lock()
	defer b.announceMu.Unlock()
	b.forgetReadError()
	for _, fn := range b.readDescriptionChange() {
		fn()
	}
}

func (b *Source) readAndAnnounce() {
	b.announceMu.Lock()
	defer b.announceMu.Unlock()
	for _, fn := range b.readDescriptionChange() {
		fn()
	}
}

// isProviding reports whether the plugin is the one that provides the search source now: it is not where it is
// switched off.
func isProviding(plugins Plugins, pluginID string) bool {
	found, err := plugins.ResolveCapability(bridge.CapabilitySearchSource)
	return err == nil && found.Manifest.ID == pluginID
}

func (b *Source) readDescriptionChange() []func() {
	b.changeMu.Lock()
	defer b.changeMu.Unlock()
	if !isProviding(b.plugins, b.service.PluginID) {
		b.current.Store(&description{})
		b.reportReadError(nil)
		return b.takeChange(searchsource.Description{})
	}
	// This read runs in the background. A source served through a connection may need the plugin of that
	// connection started first, so the read has the same limit as any other read of the description.
	ctx, cancel := context.WithTimeout(b.retry.getLife(), transport.ModelInfoTimeout)
	defer cancel()
	client, call, err := b.service.OpenForQuestion(plugindomain.WithBackground(ctx, plugindomain.WhoSettings), "describe search source")
	if err != nil {
		b.reportReadError(fmt.Errorf("open search source %s: %w", b.service.PluginID, err))
		return nil
	}
	read, readErr := readDescription(ctx, client)
	if readErr != nil {
		b.reportReadError(errors.Join(readFailure(b.service.PluginID, readErr), call.Close()))
		return nil
	}
	if err := call.Close(); err != nil {
		b.reportReadError(err)
		return nil
	}
	b.kept.put(b.service.PluginID, read)
	b.current.Store(&read)
	b.reportReadError(nil)
	return b.takeChange(read.source)
}

// takeChange records described as announced and returns the listeners to run, and none where it is the
// description last announced. The caller holds changeMu.
func (b *Source) takeChange(described searchsource.Description) []func() {
	if described == b.announced {
		return nil
	}
	b.announced = described
	return slices.Clone(b.listeners)
}

// findSwitchedOff returns the plugin with the lowest id that declares the search source, where err is that every
// plugin that declares it is switched off.
func findSwitchedOff(plugins WatchedPlugins, err error) (pluginID string, isOff bool) {
	var missing *plugindomain.UnavailableError
	if !errors.As(err, &missing) || missing.Reason != plugindomain.Disabled {
		return "", false
	}
	for _, p := range plugins.ListPlugins() {
		if p.Manifest.Capabilities.Has(bridge.CapabilitySearchSource) {
			return p.Manifest.ID, true
		}
	}
	return "", false
}
