import { watch } from 'vue'
import { doc } from '@numen/ui'
import type { WindowPlatform } from '../lib/corners'
import { resolveScrollBars } from '../lib/scrollBars'

/**
 * Marks the root of the page with the scroll bars the window draws, as `data-scroll-bars`, and
 * again whenever the setting or the platform changes. The rules of `@numen/ui` that draw the page's
 * own scroll bars are gated on it. Returns the stop of the watch.
 */
export function followScrollBars(
  readSetting: () => unknown,
  readPlatform: () => WindowPlatform,
  root: HTMLElement = doc.documentElement,
): () => void {
  return watch(
    () => resolveScrollBars(readSetting(), readPlatform()),
    (scrollBars) => {
      root.dataset['scrollBars'] = scrollBars
    },
    { immediate: true },
  )
}
