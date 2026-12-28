/** The state of one open file as a test sets it: read, with nothing unsaved. */
import { applyTabEvent, takeText, type Tab, type Transition } from '@/shared/model/buffer/tab'

export const createBufferTab = (overrides: Partial<Tab> = {}): Tab => ({
  path: 'Note.md',
  savedText: 'one',
  revision: 'a1',
  editorText: 'one',
  isEdited: false,
  pendingWrite: null,
  unansweredText: null,
  hasPendingWrite: false,
  hasPendingRead: false,
  isDeleted: false,
  since: null,
  reading: 1,
  error: null,
  ...overrides,
})

/** The person changes the text on screen, and the tab then asks the editor for it. */
export const editTab = (tab: Tab, text: string, at: number): Transition => {
  const { tab: edited, effects } = applyTabEvent(tab, { kind: 'edited', at })
  return { tab: takeText(edited, () => text), effects }
}
