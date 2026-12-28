// Package settings provides settings RPC handlers for the editor window.
package settings

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/watchstream"
	setting "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// Handler answers every setting read and written.
type Handler struct {
	Values
	PathChoice
}

// PathChoice answers ChoosePluginPath. A build with no native dialog uses the generated
// UnimplementedSettingsServiceHandler.
type PathChoice interface {
	ChoosePluginPath(context.Context, *connect.Request[v1.ChoosePluginPathRequest]) (*connect.Response[v1.ChoosePluginPathResponse], error)
}

// Values answers the reads and writes of the settings.
type Values struct {
	get   *setting.Get
	write *setting.WriteSettings
	watch *setting.WatchSettingChanges
}

func NewValues(get *setting.Get, write *setting.WriteSettings, watch *setting.WatchSettingChanges) Values {
	return Values{get: get, write: write, watch: watch}
}

// NewHandler is the handler of SettingsService over its values and the choice of a path.
func NewHandler(values Values, choice PathChoice) *Handler {
	return &Handler{Values: values, PathChoice: choice}
}

// PathChooser shows the machine's native picker for a plugin's path setting.
type PathChooser struct {
	choosePath *setting.ChoosePluginPath
}

func NewPathChooser(choosePath *setting.ChoosePluginPath) *PathChooser {
	return &PathChooser{choosePath: choosePath}
}

// GetSettings returns every setting of the file this installation is configured in.
func (h *Values) GetSettings(
	_ context.Context, _ *connect.Request[v1.GetSettingsRequest],
) (*connect.Response[v1.GetSettingsResponse], error) {
	got, err := h.get.Execute()
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	reply := &v1.GetSettingsResponse{
		SettingsJson: got.Written,
		Version:      got.Version,
		Path:         got.Path,
		Plugins:      NewWirePluginInfos(got.Plugins),
		App:          newWirePluginSettings(got.App),
		AppGroups:    newWireSettingGroups(got.AppGroups),
	}
	return connect.NewResponse(reply), nil
}

// WriteSettings writes settings into that file. A value the settings could not
// be read out of again is the client's to correct, and the file is left as it
// was.
func (h *Values) WriteSettings(
	_ context.Context, r *connect.Request[v1.WriteSettingsRequest],
) (*connect.Response[v1.WriteSettingsResponse], error) {
	content := make([]settingsdomain.Setting, 0, len(r.Msg.GetSettings()))
	for _, one := range r.Msg.GetSettings() {
		content = append(content, settingsdomain.Setting{Path: one.GetKeyPath(), JSON: one.GetValue()})
	}
	applied, err := h.write.Write(content)
	if err != nil {
		if errors.Is(err, settingsdomain.ErrNotASetting) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.WriteSettingsResponse{SettingsJson: applied.Written, Version: applied.Version}), nil
}

func newWireSettings(target []settingsdomain.Setting) []*v1.Setting {
	content := make([]*v1.Setting, 0, len(target))
	for _, one := range target {
		content = append(content, &v1.Setting{KeyPath: one.Path, Value: one.JSON})
	}
	return content
}

func newWireCompute(info plugin.Info) *v1.ManifestCompute {
	if info.Compute == nil {
		return nil
	}
	return &v1.ManifestCompute{Accelerator: info.Compute.Accelerator, Threads: info.Compute.Threads}
}

// NewWirePluginInfos is the discovered plugins and their declarative settings, as the wire carries it.
func NewWirePluginInfos(target []plugin.Info) []*v1.PluginInfo {
	infos := make([]*v1.PluginInfo, 0, len(target))
	for _, one := range target {
		infos = append(infos, &v1.PluginInfo{
			Id:             one.ID,
			Name:           one.Name,
			Version:        one.Version,
			Description:    one.Description,
			Capabilities:   one.Capabilities,
			Settings:       newWirePluginSettings(one.Settings),
			IsActive:       one.IsActive,
			Permissions:    one.Permissions,
			HasFrontend:    one.HasFrontend,
			HasBackend:     one.HasBackend,
			Readers:        newWireReaders(one.Readers),
			SettingsViews:  newWireSettingsViews(one.SettingsViews),
			SettingsTabs:   newWireSettingsTabs(one.SettingsTabs),
			SettingGroups:  newWireSettingGroups(one.SettingGroups),
			Contributions:  newWireContributions(one.Contributions),
			IsOffByDefault: one.IsOffByDefault,
			Compute:        newWireCompute(one),
			Locales:        one.Locales,
		})
	}
	return infos
}

func newWirePluginSettings(target []plugin.Setting) []*v1.PluginSetting {
	settings := make([]*v1.PluginSetting, 0, len(target))
	for _, s := range target {
		settings = append(settings, &v1.PluginSetting{
			Key:           s.Key,
			Type:          s.Type,
			Title:         s.Title,
			Description:   s.Description,
			Details:       s.Details,
			Group:         s.Group,
			DefaultJson:   s.DefaultJSON,
			IsPalette:     s.Palette,
			Icon:          s.Icon,
			Options:       newWireOptions(s.Options),
			Min:           s.Min,
			Max:           s.Max,
			Step:          s.Step,
			OptionsBy:     newWireOptionsBy(s.OptionsBy),
			When:          newWireCondition(s.When),
			Accept:        s.Accept,
			IsMultiple:    s.Multiple,
			IsPreview:     s.Preview,
			OptionsFrom:   s.OptionsFrom,
			Operations:    s.Operations,
			IsDiscover:    s.Discover,
			ActiveOptions: newWireOptions(s.ActiveOptions),
			IsShown:       s.IsShown,
			ValueJson:     s.ValueJSON,
		})
	}
	return settings
}

func newWireOptions(target manifest.SettingOptions) []*v1.Option {
	if len(target) == 0 {
		return nil
	}
	options := make([]*v1.Option, 0, len(target))
	for _, one := range target {
		options = append(options, newWireOption(one))
	}
	return options
}

func newWireOption(one manifest.SettingOption) *v1.Option {
	return &v1.Option{Value: one.Value, Title: one.Title, Detail: one.Detail, When: one.When}
}

func newWireOptionsBy(target *manifest.OptionsBy) *v1.PluginSettingOptionsBy {
	if target == nil {
		return nil
	}
	options := make(map[string]*v1.PluginSettingOptions, len(target.Options))
	for value, list := range target.Options {
		options[value] = &v1.PluginSettingOptions{Options: newWireOptions(list)}
	}
	return &v1.PluginSettingOptionsBy{Setting: target.Setting, Options: options}
}

func newWireCondition(target *manifest.Condition) *v1.PluginSettingCondition {
	if target == nil {
		return nil
	}
	return &v1.PluginSettingCondition{Setting: target.Setting, Is: target.Is}
}

// ChoosePluginPath shows the machine's native picker for a plugin's path setting
// and writes the chosen path. A path the setting does not accept returns the reason.
func (h *PathChooser) ChoosePluginPath(
	ctx context.Context, r *connect.Request[v1.ChoosePluginPathRequest],
) (*connect.Response[v1.ChoosePluginPathResponse], error) {
	chosen, err := h.choosePath.Execute(ctx, r.Msg.GetPluginId(), r.Msg.GetKey())
	reply := &v1.ChoosePluginPathResponse{Path: chosen.Path, IsChosen: chosen.IsChosen}
	var refused *settingsdomain.NotASettingError
	switch {
	case errors.As(err, &refused):
		reply.Problem = describeRefusedPath(refused.Reason)
	case errors.Is(err, setting.ErrNoPathSetting):
		return nil, connect.NewError(connect.CodeNotFound, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	}
	return connect.NewResponse(reply), nil
}

func describeRefusedPath(reason error) string {
	switch {
	case errors.Is(reason, settingsdomain.ErrPathNotFound):
		return "settings.pathNotFound"
	case errors.Is(reason, settingsdomain.ErrPathNotAFile):
		return "settings.pathNotAFile"
	case errors.Is(reason, settingsdomain.ErrPathNotAccepted):
		return "settings.pathNotAccepted"
	}
	return reason.Error()
}

func newWireSettingGroups(groups []manifest.SettingGroup) []*v1.PluginSettingGroup {
	out := make([]*v1.PluginSettingGroup, 0, len(groups))
	for _, one := range groups {
		out = append(out, &v1.PluginSettingGroup{Id: one.ID, Title: one.Title})
	}
	return out
}

func newWireSettingsViews(views []manifest.SettingsView) []*v1.PluginSettingsView {
	out := make([]*v1.PluginSettingsView, 0, len(views))
	for _, one := range views {
		out = append(out, &v1.PluginSettingsView{Id: one.ID, Title: one.Title, Page: one.Page, Tab: one.Tab})
	}
	return out
}

func newWireSettingsTabs(tabs []manifest.SettingsTab) []*v1.PluginSettingsTab {
	out := make([]*v1.PluginSettingsTab, 0, len(tabs))
	for _, one := range tabs {
		out = append(out, &v1.PluginSettingsTab{Id: one.ID, Title: one.Title})
	}
	return out
}

func newWireReaders(readers []plugin.ReaderInfo) []*v1.PluginReader {
	out := make([]*v1.PluginReader, 0, len(readers))
	for _, one := range readers {
		out = append(out, &v1.PluginReader{Id: one.ID, Extensions: one.Extensions})
	}
	return out
}

// WatchSettings streams setting changes until the client disconnects.
func (h *Values) WatchSettings(
	ctx context.Context, _ *connect.Request[v1.WatchSettingsRequest], out *connect.ServerStream[v1.WatchSettingsResponse],
) error {
	changes, stop := h.watch.Execute()
	defer stop()
	return watchstream.RunWatch(ctx, out, keepalive, nil, func(ctx context.Context, send func(*v1.WatchSettingsResponse) error) error {
		return sendSettingChanges(ctx, changes, send)
	})
}

func sendSettingChanges(
	ctx context.Context, changes <-chan []settingsdomain.Setting, send func(*v1.WatchSettingsResponse) error,
) error {
	if err := send(&v1.WatchSettingsResponse{}); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case batch, open := <-changes:
			if !open {
				return nil
			}
			if err := send(&v1.WatchSettingsResponse{Settings: newWireSettings(batch)}); err != nil {
				return err
			}
		}
	}
}

const keepalive = 30 * time.Second
