package container

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostsearch"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	searchusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// Settings reads the settings file; an unconfigured installation returns the default settings.
func (c TestInstallation) Settings() (settingsadapter.File, error) {
	return settingswiring.CreateSettings(c.buildSettingsWiring())
}

// SetSettings returns the configuration with the values of a settings file applied.
func (c TestInstallation) SetSettings(tb testing.TB, s settingsadapter.File) TestInstallation {
	tb.Helper()
	file := hostSettingsFile{Plugins: s.Plugins, Profile: s.Performance.Profile, Device: s.Texts["compute.device"], Notices: s.Header.Notices}
	applied, err := c.Config.openApplySettings(c.Execution, c.Preferences, c.Resources, file).Execute(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}
	c.Config = c.Config.WithAppliedSettings(c.Execution, c.Preferences, c.Resources, applied)
	return c
}

type hostSettingsFile settingsdomain.HostSettings

func (f hostSettingsFile) ReadHostSettings() (settingsdomain.HostSettings, error) {
	return settingsdomain.HostSettings(f), nil
}

// DefaultSettings returns the settings of an unconfigured installation.
func DefaultSettings() settingsadapter.File {
	return settingsadapter.NewAppDeclaration().CreateDefaultFile()
}

// Themes returns the themes service the window offers.
func (c TestInstallation) Themes(warn func(text string, params map[string]string)) (*theme.Service, error) {
	return settingswiring.CreateThemeService(c.buildSettingsWiring(), 0, 0, warn)
}

// The methods below are the wiring the tests of this package reach from outside it.

func (c TestInstallation) CutNotes() chunking.CutNotes {
	return vaultwiring.CutNotes(indexPlanOf(c).ChunkPolicy)
}

func (c TestInstallation) Embedder(ctx context.Context) (searchsourceport.Source, func() error, error) {
	source, closeSource, err := sourceOf(c)(ctx, false)
	return vaultwiring.GetSourceAccess(source).SearchSource, closeSource, err
}

func (c TestInstallation) EmbedderReady() bool { return embedderReady(c) }

// EmbedderSources is the source that reads the vault into the index and the source that answers questions.
type EmbedderSources struct {
	Indexing, Asking searchsourceport.Source
}

func (c TestInstallation) Embedders(ctx context.Context) (EmbedderSources, func() error, error) {
	source, closer, err := sourceOf(c)(ctx, true)
	access := vaultwiring.GetSourceAccess(source)
	return EmbedderSources{Indexing: access.SearchSource, Asking: access.SearchSource}, closer, err
}

func (c TestInstallation) NewSearchOver(queries searchusecase.LexicalQueries, sources []searchusecase.Participant, errorHandler func(error)) searchusecase.Search {
	return searchwiring.NewSearchOver(vaultwiring.NewTextSearch(indexPlanOf(c), c.machine.ResolvedCompute.Workers), queries, sources, searchusecase.SourceStatus{ReportFailure: errorHandler})
}

func (c TestInstallation) OpenGetSettings() *settings.Get {
	return settingswiring.OpenGetSettings(c.buildSettingsWiring())
}

func (c TestInstallation) OpenWatchSettings() *settings.WatchSettingChanges {
	return settingswiring.OpenWatchSettings(c.buildSettingsWiring())
}

func (c TestInstallation) SubscribeSettingChanges() (<-chan []settingsdomain.Setting, func()) {
	return settingswiring.GetFeed(c.buildSettingsWiring()).Subscribe()
}

// SubscribeAppliedPluginSettings reports when the host finishes applying a settings batch.
func (c TestInstallation) SubscribeAppliedPluginSettings() (<-chan struct{}, func()) {
	return c.Resources.subscriptions.Changes.Subscribe()
}

func (c TestInstallation) VaultOpenerWith(db *Index, walking vaultport.VaultReaders, watcher indexing.VaultWatcher) *indexing.VaultOpener {
	return vaultwiring.CreateVaultOpenerWith(c.buildVaultWiring(), db, walking, watcher)
}

func (c TestInstallation) VaultWatcher() indexing.VaultWatcher {
	return c.buildVaultWiring().Watcher
}

// NotesShowingMoves is Notes where each move of a note in the vault the window shows also reaches view, so a
// view showing a note under its old name switches to the new name.
func NotesShowingMoves(
	c TestInstallation, db *Index, index edit.IndexUpdater, showing func() (domain.Vault, bool), view note.MoveView,
) NoteUseCases {
	return vaultwiring.CreateNoteUseCases(c.buildVaultWiring(), db, index, vaultwiring.NoteViews{Moves: note.NewTellMoveInShownVault(showing, view)})
}

func GetNoteChanges(notes NoteUseCases, report note.WriteReporter) hostvault.NoteChanges {
	return vaultwiring.GetNoteChanges(notes, report)
}

func sourceOf(c TestInstallation) vaultwiring.SourceOpener {
	return newSourceBinding(c.Execution, c.SafeMode, c.Endpoints, c.Resources, c.buildSettingsWiring().HandleError)
}

func embedderReady(c TestInstallation) bool {
	_, err := getRunningExecution(c.Execution, c.SafeMode).Runtime.Resolver.ResolveCapability(bridge.CapabilitySearchSource)
	return err == nil
}

func notifyHost(c TestInstallation, batch []settingsdomain.Setting) {
	notifyPlugins(c.buildSettingsWiring(), c.Preferences).Execute(context.Background(), batch)
}

func settingsGetSettingsAt(c settingswiring.Parts, path string) (settingsadapter.File, error) {
	return settingswiring.CreateSettingsStore(c).ReadUncheckedAt(path)
}

func Scan(c TestInstallation, db *Index) indexing.Scan {
	return vaultwiring.SearchScan(indexPlanOf(c), db)
}

func Embed(c TestInstallation, db *Index, source searchsourceport.Source, v domain.Vault) (embedchunks.Embed, error) {
	return vaultwiring.SearchEmbed(indexPlanOf(c), db, source, v)
}

func IndexTexts(c TestInstallation, db *Index, v domain.Vault) (indexing.Index, error) {
	return vaultwiring.IndexTexts(indexPlanOf(c), db, v, nil)
}

func NewSearch(c TestInstallation, db *Index, asking searchsourceport.Source, errorHandler func(error)) searchusecase.Search {
	return searchwiring.NewSearch(vaultwiring.NewTextSearch(indexPlanOf(c), c.machine.ResolvedCompute.Workers), db, asking, searchusecase.SourceStatus{ReportFailure: errorHandler})
}

// PluginSearch is the search the plugin host serves to plugins, over the search source given, reporting to the
// task list of a window.
func PluginSearch(c TestInstallation, db *Index, asking searchsourceport.Source, tasks editor.SearchTasks) hostsearch.Search {
	plan := vaultwiring.NewTextSearch(indexPlanOf(c), c.machine.ResolvedCompute.Workers)
	return searchwiring.BuildPluginSearch(plan, db, vaultwiring.SourceAccess{SearchSource: asking}, tasks, nil)
}

func FollowSetting(c TestInstallation) naming.FollowSetting {
	return settingswiring.FollowSetting(c.buildSettingsWiring())
}

func GetSettingsWriter(c TestInstallation) func(entries []settingsdomain.Setting) error {
	return settingswiring.GetSettingsWriter(c.buildSettingsWiring())
}

// UnsubscribeHost stops the settings subscription of the plugin host before a test ends.
func UnsubscribeHost(c TestInstallation) {
	OpenStopFollowingSettings(c.Preferences, c.Resources).Execute()
}

func VaultReaders(c TestInstallation) vaultport.VaultReaders {
	return c.buildVaultWiring().Readers
}

func UpdateIndex(c TestInstallation, db *Index) edit.IndexUpdater {
	refresh := vaultwiring.CreateRefresh(c.buildVaultWiring(), db, db.Notes().Repository())
	return func(ctx context.Context, v domain.Vault, paths []string) error {
		_, err := refresh.Execute(ctx, v, paths)
		return err
	}
}

func Moves(c TestInstallation, ctx context.Context) (<-chan struct{}, error) {
	access := c.buildVaultWiring()
	return vaultwiring.WatchMoves(ctx, access.IndexPath, access.Watcher)
}

func Notes(c TestInstallation, db *Index, index edit.IndexUpdater) NoteUseCases {
	return vaultwiring.CreateNoteUseCases(c.buildVaultWiring(), db, index, vaultwiring.NoteViews{})
}

func VaultOpener(c TestInstallation, db *Index) *indexing.VaultOpener {
	return vaultwiring.CreateVaultOpener(c.buildVaultWiring(), db)
}

func InstallPluginVault(c TestInstallation, db *Index, current func() (domain.Vault, bool), hooks PluginVaultHooks) error {
	vaults, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return err
	}
	return installPluginVault(c.buildPluginInstall(), c.buildVaultWiring(), vaults, db, current, hooks)
}

func indexPlanOf(c TestInstallation) vaultwiring.IndexPlan {
	_, search, _ := buildVaultSearch(c.Config, c.Execution, c.Preferences, c.Resources, nil)
	return search
}

// OpenIndexedVault is the index plan and the parts of an open vault, with the text versions of its files.
func OpenIndexedVault(c TestInstallation, db *Index) (vaultwiring.IndexPlan, vaultwiring.Parts) {
	_, plan, parts := buildVaultSearch(c.Config, c.Execution, c.Preferences, c.Resources, nil)
	return openIndexedVault(plan, parts, db, getRunningExecution(c.Execution, c.SafeMode))
}

func ReadWholeVault(c TestInstallation,
	ctx context.Context, db *Index, source searchsourceport.Source, v domain.Vault,
) (indexing.ReadWholeVault, error) {
	read, err := vaultwiring.ReadWholeVault(indexPlanOf(c), db, source, v, GetRefresh(c, db))
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	return read, read.Fit(ctx)
}

type TestInstallation struct {
	Config
	*TestPlugins
	*Resources
}

// SetClock makes the use cases assembled for the installation read the clock.
func (c TestInstallation) SetClock(clock vaultwiring.Clock) { c.Resources.now = clock }

func NewTestInstallation(c Config, host *TestPlugins) TestInstallation {
	if host == nil {
		host = &TestPlugins{}
	}
	execution, preferences, endpoints := PreparePluginHost(host.Execution, host.Preferences, host.Endpoints, c.SafeMode)
	return TestInstallation{Config: c, TestPlugins: &TestPlugins{Execution: execution, Preferences: preferences, Endpoints: endpoints}, Resources: NewResources()}
}

func (c TestInstallation) buildSettingsWiring() settingswiring.Parts {
	return createSettingsWiring(c.Config, c.Execution, c.Preferences, c.Resources)
}

func (c TestInstallation) buildPluginInstall() pluginInstall {
	install := newPluginInstall(c.Config, c.Preferences, c.Endpoints, c.Resources)
	return install
}

func (c TestInstallation) buildVaultWiring() vaultwiring.Parts {
	_, _, vault := buildVaultSearch(c.Config, c.Execution, c.Preferences, c.Resources, nil)
	return vault
}

type TestPlugins struct {
	Execution   *PluginExecution
	Preferences *PluginPreferences
	Endpoints   *PluginEndpoints
}

func AdaptTestPlugins(management *PluginManagement, supervision *PluginSupervision) *TestPlugins {
	execution, preferences, endpoints := CreatePluginHost(management, supervision)
	return &TestPlugins{Execution: execution, Preferences: preferences, Endpoints: endpoints}
}

func SetStorageRoots(supervision *PluginSupervision, cacheRoot, dataRoot string) {
	supervision.Storage.SetStorageRoots(cacheRoot, dataRoot)
}

func UpdateLent(plugins *TestPlugins, update func(*hostendpoint.Lent)) {
	plugins.Endpoints.lender.Update(update)
}

func GetPluginConfig(plugins *TestPlugins) settings.PluginConfig {
	return plugins.Preferences.configuration.PluginConfig
}

func SetPluginConfig(plugins *TestPlugins, config settings.PluginConfig) {
	plugins.Preferences.configuration.PluginConfig = config
}

func GetChunkTokens(res *Resources) *sourcebridge.ChunkTokens { return res.chunks }

func GetRefresh(c TestInstallation, db *Index) indexing.Refresh {
	return vaultwiring.CreateRefresh(c.buildVaultWiring(), db, db.Notes().Repository())
}

func (c TestInstallation) openTextVersions(db *Index) *vaultwiring.TextVersions {
	return vaultwiring.NewTextVersions(vaultwiring.TextVersionDeps{
		Options: vaultconfig.Options{ServiceDir: c.ServiceDir}, Clock: GetClock(c.Resources), AbsentFiles: db.Vaults().AbsentFiles(),
	}, getRunningExecution(c.Execution, c.SafeMode).Runtime.Listing, db)
}

// These aliases let external container tests inspect the composition they exercise.
type Index = vaultwiring.Index
type PluginVaultHooks = pluginVaultHooks
type NoteUseCases = vaultwiring.NoteUseCases

func OpenIndex(c Config, res *Resources, ctx context.Context) (*Index, error) {
	return c.openIndex(res, ctx)
}
