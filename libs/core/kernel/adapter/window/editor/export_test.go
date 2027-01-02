package editor

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/command"
	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	mediawindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/media"
	notewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/search"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/settings"
	windowtext "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

// Services is the handlers a window answers through, one for each service of the schema, for the
// tests that call a handler without the HTTP stack, or put a window together from the handlers they
// choose.
type Services struct {
	state *testWindow

	File    *filewindow.Handler
	Note    *notewindow.Handler
	Command *command.Handler
	Media   *mediawindow.Handler

	Themes numenv1connect.ThemeServiceHandler

	PluginServices PluginServices

	Plugin numenv1connect.PluginProcessServiceHandler

	Extra []Route

	getPluginDir    func(id string) (string, bool)
	getInstalledDir func(id string) (string, bool)

	server *FileServer

	readers     vaultport.VaultReaders
	pluginFiles *file.OpenPluginFile
	mediaTypes  *file.GetMediaType
	readerTypes contenttypeport.ReaderTypes

	resolve *file.ResolveAddress

	NoteCases NoteUseCases
}

// NoteUseCases are the use cases a test gives the notes service. A use case left nil is one the
// test does not call.
type NoteUseCases struct {
	Read         *note.Read
	Write        *note.Write
	Create       *note.Create
	Rename       *note.Rename
	OpeningNote  *query.GetOpeningNote
	Headings     *query.ListHeadings
	RelatedNotes *query.GetRelatedNotesView
	ResolveLinks *query.ResolveLinks
}

// UseNotes builds the notes service over NoteCases.
func (s *Services) UseNotes() {
	use := s.NoteCases
	writes := s.state.Writes
	s.Note = notewindow.NewHandler(
		s.state.Notices,
		notewindow.NewProse(s.state, use.Read, use.Write, use.Create, use.Rename, &s.state.writeReport),
		notewindow.NewOutline(s.state, use.OpeningNote, use.RelatedNotes, use.Headings),
		notewindow.NewLinks(s.state, use.ResolveLinks, nil, nil, writes.ReportIndex),
		notewindow.NewConnections(s.state, nil, nil, nil, nil, nil),
	)
}

func createServices(state *testWindow) *Services {
	services := &Services{
		state: state,
		File: filewindow.NewHandler(
			filewindow.NewFolders(state, nil, nil, nil),
			filewindow.NewChanges(state, state.Notices, nil, nil, nil, nil),
			nil, nil, nil,
		),
		Command: newEmptyCommandHandler(state),
		Media:   mediawindow.NewHandler(state, nil),
		Plugin:  numenv1connect.UnimplementedPluginProcessServiceHandler{},
		server:  NewFileServer(state, state.Window, nil),
	}
	services.Extra = []Route{
		RouteOf(state, search.NewHandler(state, nil, nil, searchcancel.NewSearches(testsupport.NewClock()), search.IndexStats{Stats: nil, Source: nil}), search.NewRoute),
		RouteOf(state, settings.NewHandler(settings.Values{}, settings.NewUnavailablePathChoice()), settings.NewRoute),
		RouteOf[windowtext.Service](state, windowtext.NewHandler(state, nil), windowtext.NewRoute),
	}
	services.UseNotes()
	return services
}

func newBareServices() *Services { return createServices(newTestWindow(run.NewTasks(), nil, nil)) }

// NewHandler is the handler of the pages with these services in front of them.
func (s *Services) NewHandler(files http.Handler, named ...string) http.Handler {
	return s.pages().newHandler(files, named...)
}

func (s *Services) pages() pageSet {
	counted := s.state.Gate.CountQuestions()
	var routes []Route
	path, served := numenv1connect.NewFileServiceHandler(s.File, counted)
	routes = append(routes, NewRoute(path, served))
	path, served = numenv1connect.NewNoteServiceHandler(s.Note, counted)
	routes = append(routes, NewRoute(path, served))
	path, served = numenv1connect.NewWindowServiceHandler(s.state.Window, counted)
	routes = append(routes, NewRoute(path, served))
	path, served = numenv1connect.NewMediaServiceHandler(s.Media, counted)
	routes = append(routes, NewRoute(path, served))
	path, served = numenv1connect.NewCommandServiceHandler(s.Command, counted)
	routes = append(routes, NewRoute(path, served))
	path, served = numenv1connect.NewPluginProcessServiceHandler(s.Plugin, counted)
	routes = append(routes, NewRoute(path, served))
	if s.Themes != nil {
		path, served = numenv1connect.NewThemeServiceHandler(s.Themes, counted)
		routes = append(routes, NewRoute(path, served))
	}
	routes = append(routes, s.Extra...)
	return pageSet{window: s.state.PageAccess, routes: routes, themes: s.Themes, plugins: s.PluginServices, dirs: s.pluginDirs(), assets: s.server.open}
}

func (s *Services) pluginDirs() PluginDirs {
	if s.getPluginDir == nil && s.getInstalledDir == nil {
		return nil
	}
	none := func(string) (string, bool) { return "", false }
	enabled, installed := s.getPluginDir, s.getInstalledDir
	if enabled == nil {
		enabled = none
	}
	if installed == nil {
		installed = none
	}
	return NewPluginDirs(enabled, installed)
}

// RouteOf is the route of a handler built by its own package: the path it serves and the handler
// that serves it come from build, counted the way the container counts them.
func RouteOf[H any](state *testWindow, handler H, build func(H, ...connect.HandlerOption) (string, http.Handler)) Route {
	path, served := build(handler, state.Gate.CountQuestions())
	return NewRoute(path, served)
}

// Mount puts the route in the place of the one served at its path, or beside them.
func (s *Services) Mount(route Route) {
	for i, one := range s.Extra {
		if one.path == route.path {
			s.Extra[i] = route
			return
		}
	}
	s.Extra = append(s.Extra, route)
}

func (s *Services) storePlayingLoopback(playing *Loopback) { s.state.Media.playing.Store(playing) }

func (s *Services) readFiles(readers vaultport.VaultReaders, openPluginFile *file.OpenPluginFile, mediaTypes *file.GetMediaType) {
	s.readers, s.pluginFiles, s.mediaTypes = readers, openPluginFile, mediaTypes
	s.findVaults(nil)
	s.resolve = file.NewResolveAddress(file.NewStatFile(readers), openPluginFile, mediaTypes, s.state.Media.GetMediaAddress, s.state.Media.GetPluginFileAddress)
	s.Media = mediawindow.NewHandler(s.state, s.resolve)
}

func (s *Services) findVaults(find vaultport.VaultLookup) {
	s.server.open = file.NewOpenVaultFile(find, file.NewOpenFile(s.readers), s.pluginFiles, s.mediaTypes, s.readerTypes)
}

// ViewOf is the view of the window as the core asks it to show something.
func ViewOf(notices *Notices) windowsession.View {
	return windowsession.NewView(&notices.Places, &notices.Edits, &notices.ChangeEvents)
}

func newEmptyCommandHandler(state *testWindow) *command.Handler {
	list := plugincommand.NewList(noCommands{}, nil, when.NewConditions())
	run := plugincommand.NewRunner(noCommands{}, noCommands{}, noContentTypes{}, nil, nil, when.NewConditions())
	return command.NewHandler(state, plugincommand.NewListCommands(list, noContentTypes{}), plugincommand.NewRunCommand(list, run, nil), plugincommand.NewListItems(list, nil, run, nil), func(error) {})
}

// noCommands is a plugin host with no plugin.
type noCommands struct{}

func (noCommands) ListCommands() []plugin.CommandEntry       { return nil }
func (noCommands) ListSlots() []plugin.SlotEntry             { return nil }
func (noCommands) ListKeybindings() []plugin.KeybindingEntry { return nil }
func (noCommands) ListHandlers() []plugin.CommandEntry       { return nil }
func (noCommands) GetParts(string) plugin.Parts              { return plugin.Parts{} }
func (noCommands) RunCommand(context.Context, plugin.CommandCall) (plugin.CommandResult, error) {
	return plugin.CommandResult{}, domain.ErrUnavailable
}

// noContentTypes is a table that gives no file a type.
type noContentTypes struct{}

func (noContentTypes) GetContentType(string) domain.ContentType   { return domain.UnknownContentType }
func (noContentTypes) ListExtensions(domain.ContentType) []string { return nil }

// PagesOf returns the request gates used by the running installation.
func PagesOf(o *Installation) *PageAccess { return o.pages.window }

// SessionOf returns the editor session displayed by the running installation.
func SessionOf(t *testing.T, o *Installation) *Session {
	t.Helper()
	session, ok := o.pages.window.session.(*Session)
	if !ok {
		t.Fatal("editor integration fixture needs a running session")
	}
	return session
}
