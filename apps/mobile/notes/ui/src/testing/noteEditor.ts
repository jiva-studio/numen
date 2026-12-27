/**
 * The note page of a unit test: the real editor of the plugin Notes, started on the plugin host of the phone, and
 * what a person does in it. The stories run in a browser and do not use this file.
 */
import { ref } from 'vue'
import { flushPromises, type VueWrapper } from '@vue/test-utils'
import { createStoryPhone, startPlex } from '@/testing/home'
import { NOTES_PLUGIN } from '@/testing/home/fixtures/pluginFiles'

interface EditorPage {
  getTextElement(page: HTMLElement): HTMLElement
  getElementsAroundText(page: HTMLElement): readonly HTMLElement[]
  readMarkdown(page: HTMLElement): string
  readDrawnText(page: HTMLElement): string
  isEditable(page: HTMLElement): boolean
  writeMarkdown(page: HTMLElement, text: string): void
  composeLine(page: HTMLElement, index: number, text: string): void
  sendComposition(page: HTMLElement, type: 'compositionstart' | 'compositionend'): void
  tapLink(page: HTMLElement, words: string): void
}

const [editor] = Object.values(
  import.meta.glob<EditorPage>('../../../../../../plugins/notes/frontend/testing/editorPage.ts', {
    eager: true,
  }),
)

/** The plugins of the home screen with Notes started, as the app hands them to it. */
export async function startNoteEditor() {
  const core = createStoryPhone()
  const { phone } = await startPlex(
    {
      clients: core.clients,
      getEntries: core.getEntries,
      lastPath: ref(null),
      plexPath: ref(null),
      open: () => undefined,
      askNewNote: () => undefined,
    },
    [NOTES_PLUGIN],
  )
  return { kinds: phone.kinds.value, styles: phone.styles, isLoading: false, failure: '' }
}

const getPage = (app: VueWrapper): HTMLElement =>
  app.get<HTMLElement>('[data-testid="note-page"]').element

/** The element that holds the text of the open note and takes the keyboard. */
export const getTextElement = (app: VueWrapper): HTMLElement => editor.getTextElement(getPage(app))

/** The elements of the note page the text can scroll in. */
export const getScrollers = (app: VueWrapper): readonly HTMLElement[] =>
  editor.getElementsAroundText(getPage(app))

/** The Markdown the open note holds. */
export const readMarkdown = (app: VueWrapper): string => editor.readMarkdown(getPage(app))

/** The text of the open note as the person sees it. */
export const readDrawnText = (app: VueWrapper): string => editor.readDrawnText(getPage(app))

export const isNoteEditable = (app: VueWrapper): boolean => editor.isEditable(getPage(app))

/** Taps Edit unless the note is edited already, and types `text` over the whole note. */
export async function editNote(app: VueWrapper, text: string): Promise<void> {
  if (!isNoteEditable(app)) {
    await app.get('[data-testid="edit"]').trigger('click')
    await flushPromises()
  }
  editor.writeMarkdown(getPage(app), text)
  await flushPromises()
}

export async function composeLine(app: VueWrapper, index: number, text: string): Promise<void> {
  editor.composeLine(getPage(app), index, text)
  await flushPromises()
}

export async function sendComposition(
  app: VueWrapper,
  type: 'compositionstart' | 'compositionend',
): Promise<void> {
  editor.sendComposition(getPage(app), type)
  await flushPromises()
}

export async function followNoteLink(app: VueWrapper, words: string): Promise<void> {
  editor.tapLink(getPage(app), words)
  await flushPromises()
}
