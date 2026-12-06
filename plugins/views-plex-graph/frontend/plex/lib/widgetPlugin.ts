/** The id of the plugin that placed a widget: the part of its key before the first slash. */
export function getWidgetPluginId(widget: { readonly key: string }): string {
  return widget.key.split('/')[0] ?? ''
}
