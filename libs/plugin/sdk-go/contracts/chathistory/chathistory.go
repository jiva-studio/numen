// Package chathistory is the contract of the vault's chat history: the names under which a plugin reaches it through
// the core. The messages of its service are in the TypeScript contract, whose callers are frontends.
package chathistory

const (
	// PluginID is the id of the plugin that keeps the chats. It names its service, its store and its collection.
	PluginID = "md.numen.agents.chat.history"
	// Collection is the search collection of the chats.
	Collection = "chats"
)
