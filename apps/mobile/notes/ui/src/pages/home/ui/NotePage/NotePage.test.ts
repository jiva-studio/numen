/**
 * The page of a note on the home screen: the note is read and edited in the editor of the plugin Notes, over the real
 * note client.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createVaultFile } from '@/entities/file'
import { createNoteApi, type NoteApi } from '@/entities/note'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { FIRST_HASH, createNoteAnswers, getWrittenHash } from '@/shared/testing/noteAnswers'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import {
  editNote,
  followNoteLink,
  getScrollers,
  getTextElement,
  isNoteEditable,
  readDrawnText,
  readMarkdown,
  startNoteEditor,
} from '@/testing/noteEditor'
import HomeScreen from '../HomeScreen/HomeScreen.vue'

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }

const PEAS = 'Peas.md'
const BEANS = 'Beds/Beans.md'
const PEAS_TEXT = '# Peas\n\n## Rows\n\nSow them **early** next to [[Beans]].\n'
const TEXTS = {
  [PEAS]: PEAS_TEXT,
  [BEANS]: 'Back to [[Peas]] or on to [[Beds/Kale]]\n',
  'Beds/Kale.md': 'Kale\n',
}

const LOADING = '[data-testid="note-loading"]'
const FAILURE = '[data-testid="note-failure"]'

const plugins = await startNoteEditor()

async function openNote(
  path: string,
  options: { plugins?: typeof plugins; notes?: Partial<NoteApi> } = {},
) {
  const core = createNoteAnswers(TEXTS)
  const phone = createStoryPhone({ health: [] })
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: { id: 'garden', name: 'Garden' },
      notes: { ...createNoteApi(core.clients.notes), ...options.notes },
      files: {
        ...phone.files,
        listVaultFiles: () =>
          Promise.resolve(Object.keys(TEXTS).map((one) => createVaultFile(one, true, false))),
      },
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
      identity: phone.identity,
      watchVault: core.watch,
      syncStatus: phone.syncStatus,
      agent,
      plugins: options.plugins ?? plugins,
      device: {
        timer: NO_TIMER,
        keyboard: { getInset: () => 0, watch: () => () => undefined },
        storage: createMemoryStorage(),
      },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  await home.setProps({ requested: { path } })
  await flushPromises()
  return { core, home }
}

const getOpenPath = (home: VueWrapper) =>
  home.get('[data-testid="note-page"]').attributes('data-path')

async function tapEditOrDone(home: VueWrapper): Promise<void> {
  await home.get('[data-testid="edit"]').trigger('click')
  await flushPromises()
}

const hasFocus = (home: VueWrapper): boolean =>
  home.get('[data-testid="note-page"]').element.contains(document.activeElement)

function scrollDown(home: VueWrapper): () => readonly number[] {
  const scrolling = getScrollers(home)
  for (const one of scrolling) one.scrollTop = 300
  return () => scrolling.filter((one) => one.isConnected).map((one) => one.scrollTop)
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a note that is opened', () => {
  it('is drawn for reading, without the marks of its Markdown, under the name of its folder', async () => {
    const { home } = await openNote(PEAS)

    expect(readDrawnText(home)).toBe('Peas\n\nRows\n\nSow them early next to Beans.\n')
    expect(isNoteEditable(home)).toBe(false)
    expect(home.get('.note-page__folder').text()).toBe('Garden')
    expect(home.get('[data-testid="edit"]').attributes('aria-label')).toBe('Edit')
  })

  it('stays in reading, with no keyboard, after a tap and a double tap on its text', async () => {
    const { home } = await openNote(PEAS)
    const text = getTextElement(home)

    for (const type of [
      'mousedown',
      'mouseup',
      'click',
      'mousedown',
      'mouseup',
      'click',
      'dblclick',
    ])
      text.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, composed: true }))
    await flushPromises()

    expect(isNoteEditable(home)).toBe(false)
    expect(hasFocus(home)).toBe(false)
  })

  it.each([
    ['its title', PEAS, 'Beans', BEANS],
    ['its path', BEANS, 'Beds/Kale', 'Beds/Kale.md'],
  ])('opens the note a link names by %s', async (_name, from, words, to) => {
    const { home } = await openNote(from)

    await followNoteLink(home, words)

    expect(getOpenPath(home)).toBe(to)
    expect(isNoteEditable(home)).toBe(false)
  })

  it.each([
    ['nothing', ''],
    ['one empty line', '\n'],
  ])('opens for editing when it holds %s', async (_name, prose) => {
    const { home } = await openNote(PEAS, {
      notes: { readNote: () => Promise.resolve(asValue({ prose, stamp: null })) },
    })

    expect(isNoteEditable(home)).toBe(true)
    expect(home.get('[data-testid="edit"]').attributes('aria-label')).toBe('Done')
  })
})

describe('the head of a note', () => {
  const waitForHead = (home: VueWrapper, text: string) =>
    vi.waitFor(() => expect(home.get('.note-page__head').text()).toBe(text))

  function scrollTo(home: VueWrapper, top: number): void {
    for (const one of getScrollers(home)) {
      one.scrollTop = top
      one.dispatchEvent(new Event('scroll'))
    }
  }

  it('names the folder at the top of the note, and the note once its heading is scrolled away', async () => {
    const { home } = await openNote(PEAS)
    await waitForHead(home, 'Garden')

    scrollTo(home, 500)
    await waitForHead(home, 'Peas')

    scrollTo(home, 0)
    await waitForHead(home, 'Garden')
  })

  it('names the folder while the text of the note is read', async () => {
    let endRead = (): void => undefined
    const { home } = await openNote(BEANS, {
      notes: {
        readNote: () =>
          new Promise((resolve) => {
            endRead = () => resolve(asValue({ prose: PEAS_TEXT, stamp: null }))
          }),
      },
    })
    await new Promise((resolve) => requestAnimationFrame(resolve))
    await flushPromises()
    expect(home.get('.note-page__head').text()).toBe('Beds')

    endRead()
    await flushPromises()
    expect(readDrawnText(home)).toContain('Sow them early')
    expect(home.get('.note-page__head').text()).toBe('Beds')
  })

  it('names a note that starts with no heading at once', async () => {
    const { home } = await openNote(BEANS)

    await waitForHead(home, 'Beans')
  })
})

describe('a note that is edited', () => {
  it('becomes editable where it is after a tap on Edit, and no keyboard opens yet', async () => {
    const { home } = await openNote(PEAS)
    const text = getTextElement(home)
    const readScroll = scrollDown(home)

    await tapEditOrDone(home)

    expect(isNoteEditable(home)).toBe(true)
    expect(getTextElement(home)).toBe(text)
    expect(readScroll()).toContain(300)
    expect(new Set(readScroll())).toEqual(new Set([300]))
    expect(hasFocus(home)).toBe(false)
  })

  it('does not open the note of a link that is tapped', async () => {
    const { home } = await openNote(PEAS)
    await tapEditOrDone(home)

    await followNoteLink(home, 'Beans')

    expect(getOpenPath(home)).toBe(PEAS)
  })

  it('is saved with Done, closes the keyboard and is read again at the same place', async () => {
    const { core, home } = await openNote(PEAS)
    await editNote(home, '# Peas and beans\n')
    const text = getTextElement(home)
    text.focus()
    expect(hasFocus(home)).toBe(true)
    const readScroll = scrollDown(home)

    await tapEditOrDone(home)
    core.changeText(PEAS, { body: '# Peas and beans\n', hash: getWrittenHash(1) })
    await flushPromises()

    expect(core.writes).toEqual([
      {
        path: PEAS,
        body: '# Peas and beans\n',
        over: { prose: PEAS_TEXT, hash: FIRST_HASH },
      },
    ])
    expect(isNoteEditable(home)).toBe(false)
    expect(hasFocus(home)).toBe(false)
    expect(readDrawnText(home)).toBe('Peas and beans\n')
    expect(getTextElement(home)).toBe(text)
    expect(new Set(readScroll())).toEqual(new Set([300]))
  })

  it('writes nothing with Done when nothing was typed', async () => {
    const { core, home } = await openNote(PEAS)
    await tapEditOrDone(home)

    await tapEditOrDone(home)

    expect(core.writes).toEqual([])
    expect(isNoteEditable(home)).toBe(false)
    expect(readMarkdown(home)).toBe(PEAS_TEXT)
  })
})

describe('a note before its editor has started', () => {
  it('shows a spinner while the plugins load, and the note once they have', async () => {
    const { home } = await openNote(PEAS, { plugins: { ...NO_PLUGINS, isLoading: true } })
    expect(home.find(LOADING).exists()).toBe(true)
    expect(home.find(FAILURE).exists()).toBe(false)

    await home.setProps({ plugins })
    await flushPromises()

    expect(home.find(LOADING).exists()).toBe(false)
    expect(readDrawnText(home)).toContain('Sow them early')
  })

  it('says once why the editor did not start', async () => {
    const reason = 'The plugin did not start within 30 s'
    const { home } = await openNote(PEAS, { plugins: { ...NO_PLUGINS, failure: reason } })

    expect(home.find(LOADING).exists()).toBe(false)
    expect(home.findAll(FAILURE)).toHaveLength(1)
    expect(home.get('[data-testid="note-page"]').text().split(reason)).toHaveLength(2)
  })

  it('is drawn once its editor is there, though other plugins are still loading', async () => {
    const { home } = await openNote(PEAS, { plugins: { ...plugins, isLoading: true } })

    expect(home.find(LOADING).exists()).toBe(false)
    expect(readDrawnText(home)).toContain('Sow them early')
  })
})
