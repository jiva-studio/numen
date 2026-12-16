import { followScrollBars, type WindowFrame } from '@numen/workbench'
import type { SettingsStore } from '@/entities/settings'

/**
 * The root of the page marked with the scroll bars `appearance.scrollBars` names on the platform of
 * the window, and marked again whenever either changes. Returns the stop.
 */
export function followWindowScrollBars(
  store: Pick<SettingsStore, 'read'>,
  frame: Pick<WindowFrame, 'platform'>,
): () => void {
  return followScrollBars(
    () => store.read.getCommittedSetting(['app', 'appearance', 'scrollBars']),
    () => frame.platform.value,
  )
}
