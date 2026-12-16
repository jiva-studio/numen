import type { WindowPlatform } from './corners'

/** Who draws the scroll bars of a window: the page itself, thin and shown on hover, or the system. */
type ScrollBars = 'numen' | 'system'

/**
 * What `auto` means on each platform. WebKitGTK paints its overlay scroll bars over everything in
 * their compositing layer, a popup included (#2537), so Linux takes the page's own.
 */
const AUTO_SCROLL_BARS: Readonly<Record<WindowPlatform, ScrollBars>> = {
  linux: 'numen',
  darwin: 'system',
  windows: 'system',
}

/** The scroll bars a window draws: the value the setting names, or for any other value what `auto` means on the platform. */
export function resolveScrollBars(setting: unknown, platform: WindowPlatform): ScrollBars {
  if (setting === 'numen' || setting === 'system') return setting
  return AUTO_SCROLL_BARS[platform]
}
