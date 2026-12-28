package plugin

import (
	"context"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// The parts of Numen that hold leases on plugins: the name of the product, and keys of the locale files of the core.
const (
	WhoNumen       = "Numen"
	WhoWindow      = "holder.window"
	WhoIndexing    = "holder.indexing"
	WhoEvents      = "holder.events"
	WhoDetection   = "holder.detection"
	WhoListeners   = "holder.listeners"
	WhoSearch      = "holder.search"
	WhoSettings    = "holder.settings"
	WhoConnections = "holder.connections"
	WhoPersistent  = "holder.persistent"
)

// Purpose is what a lease is held for: Text is a key of the locale files of the core with the values of its
// parameters, or a text that is shown as it is.
type Purpose struct {
	Text   string
	Params map[string]string
}

// Holder is who holds a lease on a plugin process and why. Who names a part of Numen. PluginID and
// ConnectionID name a plugin or a connection that asked, by id; the list of processes shows their names
// in place of Who. Params are the values of the parameters of Why, where it is a key of the locale files of
// the core or of the plugin that runs.
type Holder struct {
	Who          string
	PluginID     string
	ConnectionID string
	Why          string
	Params       map[string]string
}

// IsSameHolder reports whether two holders are the same.
func IsSameHolder(a, b Holder) bool {
	return a.Who == b.Who && a.PluginID == b.PluginID && a.ConnectionID == b.ConnectionID && a.Why == b.Why &&
		maps.Equal(a.Params, b.Params)
}

// Caller is where a call into the core came from: a part of Numen, or a plugin, or the connection a
// plugin calls for.
type Caller struct {
	Who          string
	PluginID     string
	ConnectionID string
}

func (c Caller) isSet() bool {
	return c.Who != "" || c.PluginID != "" || c.ConnectionID != ""
}

type callerKey struct{}

type purposeKey struct{}

type processKey struct{}

// WithCaller returns a context whose leases are held in the name of the caller.
func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, caller)
}

// WithCallingProcess returns the context of a call the process of the plugin made to the core.
func WithCallingProcess(ctx context.Context, pluginID string) context.Context {
	return context.WithValue(ctx, processKey{}, pluginID)
}

// IsCallingProcess reports whether the process of the plugin made the call of ctx itself. A view of the plugin that
// asks is a caller with the same id, but not its process.
func IsCallingProcess(ctx context.Context, pluginID string) bool {
	calling, ok := ctx.Value(processKey{}).(string)
	return ok && calling == pluginID
}

// WithBackground returns a context whose leases are held in the name of a part of Numen that works in
// the background.
func WithBackground(ctx context.Context, who string) context.Context {
	return WithCaller(ctx, Caller{Who: who})
}

// WithPurpose returns a context whose leases are held for the purpose, in place of the reason the
// adapter that takes the lease gives.
func WithPurpose(ctx context.Context, purpose Purpose) context.Context {
	return context.WithValue(ctx, purposeKey{}, purpose)
}

// GetCaller returns the caller of ctx, and false where it has none.
func GetCaller(ctx context.Context) (Caller, bool) {
	caller, ok := ctx.Value(callerKey{}).(Caller)
	return caller, ok && caller.isSet()
}

// GetHolder returns the holder of a lease taken under ctx: the caller of ctx, Numen where there is
// none, and the purpose of ctx where there is one, why otherwise.
func GetHolder(ctx context.Context, why Purpose) Holder {
	holder := Holder{Who: WhoNumen, Why: why.Text, Params: why.Params}
	if caller, ok := GetCaller(ctx); ok {
		holder.Who, holder.PluginID, holder.ConnectionID = caller.Who, caller.PluginID, caller.ConnectionID
	}
	if purpose, ok := ctx.Value(purposeKey{}).(Purpose); ok {
		holder.Why, holder.Params = purpose.Text, purpose.Params
	}
	return holder
}

// GetCallTitle returns the method a Connect path or a plugin method path names, in plain words: "list
// models" for "/llm.ModelService/ListModels".
func GetCallTitle(path string) string {
	trimmed := strings.Trim(path, "/")
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		trimmed = trimmed[i+1:]
	}
	var words []string
	start := 0
	runes := []rune(trimmed)
	for i := 1; i < len(runes); i++ {
		if unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1]) || runes[i] == '_' || runes[i] == '-' {
			words = append(words, string(runes[start:i]))
			start = i
			if runes[i] == '_' || runes[i] == '-' {
				start = i + 1
			}
		}
	}
	words = append(words, string(runes[start:]))
	words = slices.DeleteFunc(words, func(word string) bool { return word == "" })
	return strings.ToLower(strings.Join(words, " "))
}

// WithAskingPlugin returns a context whose leases are held in the name of the plugin, where ctx names no
// caller or the window as a whole: a view of the plugin asked.
func WithAskingPlugin(ctx context.Context, pluginID string) context.Context {
	if caller, ok := GetCaller(ctx); ok && caller != (Caller{Who: WhoWindow}) {
		return ctx
	}
	return WithCaller(ctx, Caller{PluginID: pluginID})
}
