import type { PathRename } from '@numen/plugin-sdk'
import type { Notes, OpenNotesOptions } from '../../../lib/buffer/types'
import {
  applyRead,
  isDirty,
  markGone,
  markUnreachable,
  type BufferTab,
  type ReadResult,
} from './bufferTab'

interface BufferReaderOptions {
  readonly onReplaced: OpenNotesOptions['onReplaced']
  /** Writes the tab once its edits pause. */
  scheduleWrite(id: string): void
}

const isMissing = (res: ReadResult): boolean => !res.ok && res.error === 'notFound'

/** Reads the tabs from the files: when a tab opens, when the person gives the text up, and when the file changes. */
export function createBufferReader(
  notes: Notes,
  tabs: ReadonlyMap<string, BufferTab>,
  { onReplaced, scheduleWrite }: BufferReaderOptions,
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

  /** Gives the text up for the file's version, and answers once it is read. */
  function take(tab: BufferTab): Promise<void> {
    return notes
      .read(tab.path)
      .then((res) => {
        if (!tabs.has(tab.id)) return
        if (isMissing(res) && tab.baseline !== null) {
          tab.body = tab.baseline.prose
          tab.unansweredText = null
          markGone(tab)
          return
        }
        applyRead(tab, res, tab.path)
        if (res.ok) onReplaced?.(tab.path)
      })
      .catch(() => {
        if (tabs.has(tab.id)) markUnreachable(tab)
      })
  }

  function applyReload(tab: BufferTab, res: ReadResult): void {
    if (tab.state === 'clean' && isMissing(res)) return markGone(tab)
    if (!res.ok) return
    if (tab.state === 'gone' && isDirty(tab)) {
      tab.state = 'unsaved'
      scheduleWrite(tab.id)
    } else if (tab.state === 'clean' || tab.state === 'gone') {
      applyRead(tab, res, tab.path)
      onReplaced?.(tab.path)
    }
  }

  function reload(tab: BufferTab): void {
    tab.generation += 1
    const { generation } = tab
    notes
      .read(tab.path)
      .then((res) => {
        if (tabs.has(tab.id) && tab.generation === generation) applyReload(tab, res)
      })
      .catch(() => {
        if (tabs.has(tab.id) && tab.state === 'clean') markUnreachable(tab)
      })
  }

  /** Follows the renames, then reads the changed files again. Unsaved text stays: its write keeps the other version. */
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
        if (tab.path === path && (tab.state === 'clean' || tab.state === 'gone')) reload(tab)
      }
    }
  }

  return { load, take, applyPathChanges }
}
