package pluginindex

// CollectionAccess is the text collections of the plugins as the host lends them: Sources is nil until a
// vault opens, and Read reads the text of a source from its owner.
type CollectionAccess struct {
	Sources *PluginSources
	Read    ReadSource
}
