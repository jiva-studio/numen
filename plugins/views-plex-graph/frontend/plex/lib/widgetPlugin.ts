import type { PlexWidget } from '../../plexWidgets'

/** The id of the plugin that placed a widget: the part of its key before the first slash. */
export function getWidgetPluginId(widget: Pick<PlexWidget, 'key'>): string {
  return widget.key.split('/')[0] ?? ''
}
