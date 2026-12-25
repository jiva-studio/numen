package bridge

// The capabilities the core requests from a plugin, as declared in its
// manifest.
const (
	CapabilitySearchCollection = "search.collection"
	// CapabilitySearchSource marks a plugin that serves SearchSourceService: a participant of the search.
	CapabilitySearchSource = "search.source"
	// CapabilityStoreCleanup marks a plugin that invalidates dependent data during deletion.
	CapabilityStoreCleanup = "store.cleanup"
	// CapabilityStoreEntryCleanup marks a plugin that invalidates the data depending on one deleted entry.
	CapabilityStoreEntryCleanup = "store.cleanup.entry"
	// CapabilityStoreOwner marks a plugin that fences writes to its private store during deletion.
	CapabilityStoreOwner = "store.owner"
	// CapabilityTools marks a plugin that serves PluginToolService: the tools it offers an agent.
	CapabilityTools = "tools"
	// CapabilityFilesProvider marks a plugin that serves FileProviderService: it keeps the bytes of the absent files of a vault.
	CapabilityFilesProvider = "files.provider"
	// CapabilityVaultProvider marks a plugin that serves VaultProviderService: it offers remote vaults this device can connect to a folder.
	CapabilityVaultProvider = "vault.provider"
)
