// Package command answers a window's CommandService: the commands the enabled plugins declare, and
// running one of them.
package command

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// errNoPlugin is a call of a plugin's command that names no plugin.
var errNoPlugin = errors.New("a command call names the plugin that declares the command")

// VaultProvider names the vault the window shows. A window showing none answers a vault with no ID.
type VaultProvider interface {
	GetCurrentVault() domain.Vault
}

// Handler answers CommandService over the scenarios of the plugin commands, run over the shown vault.
type Handler struct {
	vaults     VaultProvider
	listing    plugincommand.ListCommands
	runCommand plugincommand.RunCommand
	listItems  plugincommand.ListItems

	handleError func(error)
}

// NewHandler makes the handler over the scenarios that list and run the commands. handleError receives the technical
// error of a failure that is answered with the key of a sentence of the core.
func NewHandler(
	vaults VaultProvider, listing plugincommand.ListCommands, runCommand plugincommand.RunCommand, listItems plugincommand.ListItems,
	handleError func(error),
) *Handler {
	return &Handler{vaults: vaults, listing: listing, runCommand: runCommand, listItems: listItems, handleError: handleError}
}

// NewRoute is where CommandService is mounted, and what the schema generated to answer it.
func NewRoute(options connect.HandlerOption, handler *Handler) (path string, served http.Handler) {
	path, served = numenv1connect.NewCommandServiceHandler(handler, options)
	return path, served
}

// ListCommands lists the commands of every enabled plugin, whichever part of the plugin runs them; one with
// items, whose condition names version.*, is marked.
func (h *Handler) ListCommands(
	context.Context, *connect.Request[v1.ListCommandsRequest],
) (*connect.Response[v1.ListCommandsResponse], error) {
	listing := h.listing.Execute()
	commands := make([]*v1.PluginCommand, 0, len(listing.Commands))
	for _, one := range listing.Commands {
		commands = append(commands, newWireCommand(one))
	}
	return connect.NewResponse(&v1.ListCommandsResponse{Commands: commands}), nil
}

// RunPluginCommand runs one of them. A call that is not a command, matches none, fails, or is routed to no
// plugin is answered with an error code and the key of a sentence. A shared command that names no plugin runs in
// the plugin that handles the file; any other call that names none matches none.
func (h *Handler) RunPluginCommand(
	ctx context.Context, r *connect.Request[v1.RunPluginCommandRequest],
) (*connect.Response[v1.RunPluginCommandResponse], error) {
	if r.Msg.GetPluginId() == "" && !manifest.IsSharedCommand(r.Msg.GetCommand()) {
		return connect.NewResponse(h.newFailedResponse(fmt.Errorf("%w: %w", plugin.ErrUnknownCommand, errNoPlugin))), nil
	}
	result, err := h.runCommand.Execute(ctx, h.vaults.GetCurrentVault(), plugin.CommandCall{
		PluginID:  r.Msg.GetPluginId(),
		Command:   r.Msg.GetCommand(),
		Path:      r.Msg.GetPath(),
		Arguments: r.Msg.GetArguments(),
		ItemID:    r.Msg.GetItemId(),
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, connect.NewError(connect.CodeCanceled, ctxErr)
		}
		return connect.NewResponse(h.newFailedResponse(err)), nil
	}
	return connect.NewResponse(&v1.RunPluginCommandResponse{
		Message: result.Message, Params: result.Params, OpenedPath: result.OpenedPath, PluginId: result.PluginID,
	}), nil
}

func (h *Handler) newFailedResponse(err error) *v1.RunPluginCommandResponse {
	response := &v1.RunPluginCommandResponse{Error: getErrorCode(err), Message: h.reportFailure(err)}
	if failed, isFailed := errors.AsType[*plugin.CommandFailedError](err); isFailed {
		response.Params, response.PluginId = failed.Params, failed.PluginID
	}
	if refused, isRefused := errors.AsType[*plugin.CommandUnavailableError](err); isRefused {
		response.Params, response.PluginId = refused.Params, refused.PluginID
	}
	return response
}

func (h *Handler) reportFailure(err error) string {
	if failed, isFailed := errors.AsType[*plugin.CommandFailedError](err); isFailed {
		return failed.Message
	}
	if refused, isRefused := errors.AsType[*plugin.CommandUnavailableError](err); isRefused {
		return refused.Message
	}
	h.handleError(fmt.Errorf("plugin command: %w", err))
	switch getErrorCode(err) {
	case v1.ErrorCode_ERROR_CODE_NOT_FOUND:
		return "command.failed.unknown"
	case v1.ErrorCode_ERROR_CODE_INVALID:
		return "command.failed.invalid"
	case v1.ErrorCode_ERROR_CODE_UNAVAILABLE:
		return "command.failed.unavailable"
	default:
		return "command.failed"
	}
}

func getErrorCode(err error) v1.ErrorCode {
	switch {
	case errors.Is(err, plugin.ErrUnknownCommand):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND
	case errors.Is(err, plugin.ErrBadArguments):
		return v1.ErrorCode_ERROR_CODE_INVALID
	case errors.Is(err, domain.ErrUnavailable):
		return v1.ErrorCode_ERROR_CODE_UNAVAILABLE
	}
	return v1.ErrorCode_ERROR_CODE_INTERNAL
}

func newWireCommand(entry plugincommand.ListedCommand) *v1.PluginCommand {
	arguments := make([]*v1.CommandArgument, 0, len(entry.Command.Arguments))
	for _, one := range entry.Command.Arguments {
		arguments = append(arguments, &v1.CommandArgument{
			Name:       one.Name,
			Title:      one.Title,
			IsRequired: one.IsRequired,
		})
	}
	return &v1.PluginCommand{
		PluginId:  entry.PluginID,
		Id:        entry.Command.ID,
		Title:     entry.Command.Title,
		Icon:      entry.Command.Icon,
		Arguments: arguments,
		When:      entry.Command.When,
		HasItems:  entry.HasItems,
		Answers:   newWireAnswers(entry.Command.Answers),
		Warns:     newWireWarns(entry.Command.Warns),
	}
}

func newWireAnswers(answers *manifest.CommandAnswers) *v1.ManifestCommandAnswers {
	if answers == nil {
		return nil
	}
	return &v1.ManifestCommandAnswers{
		Keeps:          answers.Keeps,
		RetainedNotice: answers.RetainedNotice,
		Action:         answers.Action,
		Detail:         answers.Detail,
	}
}

func newWireWarns(warns *manifest.CommandWarns) *v1.ManifestCommandWarns {
	if warns == nil {
		return nil
	}
	return &v1.ManifestCommandWarns{Action: warns.Action, Detail: warns.Detail, Back: warns.Back}
}

func newWireKeybindings(entries []plugin.KeybindingEntry) []*v1.PluginKeybinding {
	wire := make([]*v1.PluginKeybinding, 0, len(entries))
	for _, one := range entries {
		wire = append(wire, &v1.PluginKeybinding{
			PluginId: one.PluginID,
			Keybinding: &v1.ManifestKeybinding{
				Key:     one.Keybinding.Key,
				Command: one.Keybinding.Command,
				Values:  one.Keybinding.Values,
				When:    one.Keybinding.When,
			},
		})
	}
	return wire
}

func newWireSlotEntry(one plugin.SlotEntry) *v1.PluginSlotEntry {
	entry := &v1.ManifestSlotEntry{
		Slot:   one.Entry.Slot,
		Title:  one.Entry.Title,
		Icon:   one.Entry.Icon,
		Group:  one.Entry.Group,
		When:   one.Entry.When,
		Values: one.Entry.Values,
	}
	switch {
	case one.Entry.Command != "":
		entry.Placed = &v1.ManifestSlotEntry_Command{Command: one.Entry.Command}
	case one.Entry.View != "":
		entry.Placed = &v1.ManifestSlotEntry_View{View: one.Entry.View}
	case one.Entry.Submenu != "":
		entry.Placed = &v1.ManifestSlotEntry_Submenu{Submenu: one.Entry.Submenu}
	}
	if one.Entry.Order != nil {
		order := clampToInt32(*one.Entry.Order)
		entry.Order = &order
	}
	return &v1.PluginSlotEntry{PluginId: one.PluginID, Entry: entry}
}

func clampToInt32(value int) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

// NewContributionRoute is where ContributionService is mounted, and what the schema generated to answer it.
func NewContributionRoute(options connect.HandlerOption, handler *Handler) (path string, served http.Handler) {
	path, served = numenv1connect.NewContributionServiceHandler(handler, options)
	return path, served
}

// NewVersionRoute is where TextVersionService is mounted, and what the schema generated to answer it.
func NewVersionRoute(options connect.HandlerOption, handler *Handler) (path string, served http.Handler) {
	path, served = numenv1connect.NewTextVersionServiceHandler(handler, options)
	return path, served
}

// ListContributions lists the slot entries, the slot points, the handlers of shared commands and the
// keybindings of every enabled plugin.
func (h *Handler) ListContributions(
	context.Context, *connect.Request[v1.ListContributionsRequest],
) (*connect.Response[v1.ListContributionsResponse], error) {
	listing := h.listing.Execute()
	slots := make([]*v1.PluginSlotEntry, 0, len(listing.Slots))
	for _, one := range listing.Slots {
		slots = append(slots, newWireSlotEntry(one))
	}
	points := make([]*v1.PluginSlotPoint, 0, len(listing.SlotPoints))
	for _, one := range listing.SlotPoints {
		points = append(points, &v1.PluginSlotPoint{
			PluginId: one.PluginID, Point: &v1.ManifestSlotPoint{Slot: one.Point.Slot, Title: one.Point.Title, IsMenu: one.Point.Menu},
		})
	}
	handlers := make([]*v1.PluginHandler, 0, len(listing.Handlers))
	for _, one := range listing.Handlers {
		handlers = append(handlers, &v1.PluginHandler{
			PluginId:         one.PluginID,
			Handler:          &v1.ManifestHandler{Command: one.Command.ID, Title: one.Command.Title, When: one.Command.When},
			HasItems:         one.HasItems,
			CanListFileItems: one.CanListFileItems,
			Contracts:        one.Contracts,
		})
	}
	return connect.NewResponse(&v1.ListContributionsResponse{
		Slots: slots, Handlers: handlers, Keybindings: newWireKeybindings(listing.Keybindings), SlotPoints: points,
	}), nil
}

// ListContentTypes lists the content type of a file by its extension.
func (h *Handler) ListContentTypes(
	context.Context, *connect.Request[v1.ListContentTypesRequest],
) (*connect.Response[v1.ListContentTypesResponse], error) {
	return connect.NewResponse(&v1.ListContentTypesResponse{ContentTypeByExtension: h.listing.Execute().ContentTypeByExtension}), nil
}
