/**
 * What the note page gives the note pane of the plugin Notes, and what it does with a link, over a note editor in
 * memory.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createVaultFile } from '@/entities/file'
import { createNoteEditor } from '@/features/note-editor'
import {
  editNote,
  followNoteLink,
  getTextElement,
  isNoteEditable,
  readMarkdown,
  startNoteEditor,
} from '@/testing/noteEditor'
import NotePage from './NotePage.vue'

const FILES = ['Peas.md', 'Beds/Beans.md', 'Beds/Kale.md', 'Beds/beans.pdf'].map((path) =>
  createVaultFile(path, path.endsWith('.md'), false),
)

const plugins = await startNoteEditor()

function createEditor(prose: string) {
  return createNoteEditor({
    notes: {
      readNote: () => Promise.resolve(asValue({ prose, stamp: null })),
      writeNote: () => Promise.resolve(asValue(null)),
    },
    path: 'Beds/Beans.md',
    timer: browserTimer,
    onFailure: () => undefined,
    onClose: () => undefined,
  })
}

async function openPage(prose: string) {
  const editor = createEditor(prose)
  editor.open()
  await flushPromises()
  const page = mount(NotePage, {
    attachTo: document.body,
    props: {
      file: FILES[1]!,
      vaultName: 'Garden',
      files: FILES,
      editor,
      isEditing: false,
      plugins,
      footHeight: 0,
    },
  })
  await flushPromises()
  return page
}

const hasFocus = (page: Awaited<ReturnType<typeof openPage>>): boolean => {
  const root = getTextElement(page).getRootNode()
  return root instanceof ShadowRoot && root.activeElement === getTextElement(page)
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the keyboard', () => {
  it('goes to a note with no text once it is edited', async () => {
    const page = await openPage('\n')
    expect(hasFocus(page)).toBe(false)

    await page.setProps({ isEditing: true })
    await flushPromises()

    expect(isNoteEditable(page)).toBe(true)
    expect(hasFocus(page)).toBe(true)
  })

  it('is not taken by a note with text that is edited', async () => {
    const page = await openPage('Sow them in May\n')

    await page.setProps({ isEditing: true })
    await flushPromises()

    expect(isNoteEditable(page)).toBe(true)
    expect(hasFocus(page)).toBe(false)
  })
})

describe('a note that is opened again', () => {
  it('shows its text as it is now and gives what is typed to its new editor', async () => {
    const page = await openPage('Sow them in May\n')
    const editor = createEditor('Sow them in June\n')
    editor.open()
    await flushPromises()

    await page.setProps({ editor, isEditing: true })
    await flushPromises()

    expect(readMarkdown(page)).toBe('Sow them in June\n')
    await editNote(page, 'Sow them in July\n')
    expect(editor.prose.value).toBe('Sow them in July\n')
  })
})

describe('a link in the note', () => {
  it.each([
    ['a Markdown link', '[Kale](Kale.md)', 'Kale', 'Beds/Kale.md'],
    ['a link to a heading', '[[Peas#Rows]]', 'Peas', 'Peas.md'],
  ])('opens the file of %s', async (_name, text, words, path) => {
    const page = await openPage(`See ${text} too\n`)

    await followNoteLink(page, words)

    expect(page.emitted('open')).toEqual([[path]])
    expect(page.emitted('open-link')).toBeUndefined()
  })

  it.each(['[the tide](https://example.invalid/tide)', 'https://example.invalid/tide'])(
    'opens the page of the web that %s names',
    async (text) => {
      const page = await openPage(`See ${text} too\n`)

      await followNoteLink(page, 'tide')

      expect(page.emitted('open-link')).toEqual([['https://example.invalid/tide']])
      expect(page.emitted('open')).toBeUndefined()
    },
  )

  it('does nothing when it leads nowhere', async () => {
    const page = await openPage('Write to [Anna](mailto:anna@example.invalid) too\n')

    await followNoteLink(page, 'Anna')

    expect(page.emitted('open')).toBeUndefined()
    expect(page.emitted('open-link')).toBeUndefined()
  })
})
