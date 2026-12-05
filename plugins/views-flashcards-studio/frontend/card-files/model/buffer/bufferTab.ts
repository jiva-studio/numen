import type { NoteBaseline, NoteErrorCode, Notes, State } from '../../../lib/buffer/types'
import { convertErrorCode } from '../../../lib/buffer/state'

export interface BufferTab {
  readonly id: string
  path: string
  filePath: string
  body: string
  state: State
  error: NoteErrorCode | null
  baseline: NoteBaseline | null
  keepOverride: boolean
}

export type ReadResult = Awaited<ReturnType<Notes['read']>>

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
}

export function markUnreachable(tab: BufferTab | undefined): void {
  if (!tab) return
  tab.state = 'error'
  tab.error = 'unreachable'
}
