import type { PathRename } from '@numen/plugin-sdk'
import type { Notes, OpenNotesOptions } from '../../../lib/buffer/types'
import { applyRead, markUnreachable, type BufferTab } from './bufferTab'

/** Reads the tabs from the files: when a tab opens, when the person takes the file's version, and when the file changes under a clean tab. */
export function createBufferReader(
  notes: Notes,
  tabs: ReadonlyMap<string, BufferTab>,
  onReplaced: OpenNotesOptions['onReplaced'],
) {
  function load(tab: BufferTab): void {
    notes
      .read(tab.path)
      .then((res) => {
        if (tabs.has(tab.id)) applyRead(tab, res, tab.path)
      })
      .catch(() => {
        if (tabs.has(tab.id)) markUnreachable(tab)
      })
  }

  /** Replaces the text with the file's version, and answers once it is read. */
  function take(tab: BufferTab): Promise<void> {
    return notes
      .read(tab.path)
      .then((res) => {
        if (!tabs.has(tab.id)) return
        applyRead(tab, res, tab.path)
        if (!res.ok) return
        tab.keepOverride = false
        onReplaced?.(tab.path)
      })
      .catch(() => {
        if (tabs.has(tab.id)) markUnreachable(tab)
      })
  }

  function reload(tab: BufferTab): void {
    notes
      .read(tab.path)
      .then((res) => {
        if (!res.ok) return
        tab.body = res.value.body
        tab.baseline = { prose: res.value.body, stat: res.value.at ?? '' }
        tab.filePath = res.value.at ?? tab.filePath
        onReplaced?.(tab.path)
      })
      .catch(() => markUnreachable(tab))
  }

  /** Follows the renames, then marks an unsaved tab of a changed path stale and reloads a clean one. */
  function applyPathChanges(paths: readonly string[], renames: readonly PathRename[]): void {
    for (const rename of renames) {
      for (const tab of tabs.values()) {
        if (tab.path === rename.from) {
          tab.path = rename.to
          tab.filePath = rename.to
        }
      }
    }
    for (const path of paths) {
      for (const tab of tabs.values()) {
        if (tab.path !== path) continue
        if (tab.state === 'unsaved') tab.state = 'stale'
        else if (tab.state === 'clean') reload(tab)
      }
    }
  }

  return { load, take, applyPathChanges }
}
