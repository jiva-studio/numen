/**
 * Open deck and card model buffer store for flashcards studio.
 */
import { shallowReactive } from 'vue'
import type { PathRename } from '@numen/plugin-sdk'
import type { Notes, OpenNotesOptions } from '../../../lib/buffer/types'
import { isHoldingText, type BufferTab } from './bufferTab'
import { createBufferFlush } from './bufferFlush'
import { createBufferViews } from './bufferViews'
import { createBufferReader } from './bufferReader'
import { createBufferWriter, RETRYABLE_ERRORS } from './bufferWriter'

export function openNotes(notes: Notes, options?: OpenNotesOptions) {
  const tabs = new Map<string, BufferTab>()
  const writer = createBufferWriter(notes, tabs, options?.limits)
  const reader = createBufferReader(notes, tabs, {
    onReplaced: options?.onReplaced,
    scheduleWrite: writer.schedule,
  })

  function open(id: string, path: string): void {
    const tab: BufferTab = shallowReactive({
      id,
      path,
      filePath: path,
      body: '',
      state: 'loading',
      error: null,
      baseline: null,
      shouldCreateFile: false,
      unansweredText: null,
      generation: 0,
    })
    tabs.set(id, tab)
    reader.load(tab)
  }

  /** Replaces the text of a tab, and writes it once the edits pause. */
  function setBody(id: string, body: string): void {
    const tab = tabs.get(id)
    // An edit is refused until a read returned the body: a pending read would replace it, and after a failed read there is no file version to write it against.
    if (!tab || tab.baseline === null) return
    tab.body = body
    // Only the person decides to create a removed file again.
    if (tab.state === 'gone') return
    if (tab.state === 'error' && tab.error !== null && RETRYABLE_ERRORS.includes(tab.error)) {
      tab.state = 'unsaved'
      tab.error = null
    }
    if (tab.state === 'clean' || tab.state === 'saving') {
      tab.state = 'unsaved'
    }
    writer.schedule(id)
  }

  async function close(id: string): Promise<boolean> {
    const tab = tabs.get(id)
    if (!tab) return true
    if (isHoldingText(tab) || tab.error === 'changed') return false
    writer.clear(id)
    tabs.delete(id)
    return true
  }

  function discard(id: string): void {
    writer.clear(id)
    tabs.delete(id)
  }

  const views = createBufferViews(tabs)
  const bufferFlush = createBufferFlush(tabs, writer, reader)

  return {
    open,
    close,
    discard,
    ...views,
    setBody,
    flushPending: writer.write,
    flush: bufferFlush.flush,
    keep: bufferFlush.keep,
    applyPathChanges: (paths: readonly string[], renames: readonly PathRename[] = []): void =>
      reader.applyPathChanges(paths, renames),
  }
}
