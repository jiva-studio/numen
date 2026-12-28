import type { NoteBaseline, NoteErrorCode, Notes, State } from '../../../lib/buffer/types'
import { convertErrorCode } from '../../../lib/buffer/state'

/**
 * An open file. The unanswered text is the text of a write that got no answer, so the file may have
 * it. The generation counts the reloads and the writes, so only the answer to the last one replaces
 * the text. A tab that has refused a close after a failed write is released by the next one.
 */
export interface BufferTab {
  readonly id: string
  path: string
  filePath: string
  body: string
  state: State
  error: NoteErrorCode | null
  baseline: NoteBaseline | null
  shouldCreateFile: boolean
  unansweredText: string | null
  hasRefusedClose: boolean
  generation: number
}

export type ReadResult = Awaited<ReturnType<Notes['read']>>

export const isDirty = (tab: BufferTab): boolean =>
  tab.baseline !== null && (tab.unansweredText !== null || tab.body !== tab.baseline.prose)

/** Whether the tab has text of a removed file, which only the person decides to write. */
export const isHoldingText = (tab: BufferTab): boolean => tab.state === 'gone' && isDirty(tab)

/** Puts what a read returned into the tab, or the error the read ended with. */
export function applyRead(tab: BufferTab, res: ReadResult, fallbackPath: string): void {
  if (!res.ok) {
    tab.state = 'error'
    tab.error = convertErrorCode(res.error)
    return
  }
  tab.body = res.value.body
  tab.filePath = res.value.at ?? fallbackPath
  tab.baseline = { prose: res.value.body, stat: res.value.at ?? '' }
  tab.state = 'clean'
  tab.error = null
  tab.shouldCreateFile = false
  tab.unansweredText = null
}

export function markGone(tab: BufferTab): void {
  tab.state = 'gone'
  tab.error = null
}

export function markUnreachable(tab: BufferTab | undefined): void {
  if (!tab) return
  tab.state = 'error'
  tab.error = 'unreachable'
}
