/**
 * The edits of the open note as the person leaves it in each way the home screen has, and as the note changes
 * elsewhere: what the page writes and over which version, over the real note client. The core keeps every version a
 * write is not over in a conflict copy.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createLostConnection } from '@numen/core-client/testing'
import { asValue } from '@numen/result'
import { createVaultFile } from '@/entities/file'
import { createNoteApi } from '@/entities/note'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import {
  FIRST_HASH,
  REMOVED,
  createNoteAnswers,
  getWrittenHash,
} from '@/shared/testing/noteAnswers'
import { agent, createStoryPhone } from '@/testing/home'
import {
  composeLine,
  editNote,
  isNoteEditable,
  readMarkdown,
  sendComposition,
  startNoteEditor,
} from '@/testing/noteEditor'
import HomeScreen from './HomeScreen.vue'

const LIST = 'Shopping list.md'
const COOKING = 'Cooking.md'
const TEXTS = { [LIST]: 'milk\nbread\n', [COOKING]: 'salt\n' }
const EDITED = 'milk, eggs\nbread\n'
const UNWRITABLE = '---\nmilk, eggs\n'
const FIRST_READ = { prose: TEXTS[LIST], hash: FIRST_HASH }
const ANSWER = '.home-foot [role="status"]'

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }

const plugins = await startNoteEditor()

const linking: typeof agent = {
  ...agent,
  ask: () => Promise.resolve(asValue({ text: 'See [[Cooking]]' })),
}

async function openList(timer = NO_TIMER) {
  const core = createNoteAnswers(TEXTS)
  let paths = Object.keys(TEXTS)
  const phone = createStoryPhone({ health: [] })
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: { id: 'home', name: 'Home' },
      notes: createNoteApi(core.clients.notes),
      files: {
        ...phone.files,
        listVaultFiles: () =>
          Promise.resolve(paths.map((path) => createVaultFile(path, true, false))),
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
      agent: linking,
      plugins,
      device: {
        timer,
        keyboard: { getInset: () => 0, watch: () => () => undefined },
        storage: createMemoryStorage(),
      },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  await home.setProps({ requested: { path: LIST } })
  await flushPromises()
  const removeList = async (): Promise<void> => {
    paths = [COOKING]
    core.changeText(LIST, REMOVED)
    await flushPromises()
  }
  const renameList = async (path: string): Promise<void> => {
    paths = [COOKING, path]
    core.setText(LIST, REMOVED)
    core.setText(path, { body: TEXTS[LIST], hash: FIRST_HASH })
    core.tell({ paths: [path], renamed: [{ from: LIST, to: path }] })
    await flushPromises()
  }
  return { core, home, removeList, renameList }
}

type Home = Awaited<ReturnType<typeof openList>>['home']

async function tap(home: Home, selector: string): Promise<void> {
  await home.get(selector).trigger('click')
  await flushPromises()
}

async function ask(home: Home): Promise<void> {
  await tap(home, '.message-field__agent')
  await home.get('.message-field__input').setValue('What do I cook?')
  await tap(home, '.message-field__agent')
}

async function hideApp(): Promise<void> {
  const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
  document.dispatchEvent(new Event('visibilitychange'))
  await flushPromises()
  visibility.mockRestore()
}

const getOpenPath = (home: Home) => home.get('[data-testid="note-page"]').attributes('data-path')

const isPageOpen = (home: Home): boolean =>
  home.get('section[aria-label="Page"]').attributes('inert') === undefined

const goBack = (home: Home) => tap(home, '[data-testid="back"]')

const openCookingNote = async (home: Home) => {
  await home.setProps({ requested: { path: COOKING } })
  await flushPromises()
}

const PAUSE_MS = 800

const getAlert = () => document.querySelector('[role="alert"]')?.textContent

async function wait(milliseconds: number): Promise<void> {
  await vi.advanceTimersByTimeAsync(milliseconds)
  await flushPromises()
}

const LEAVING = [
  { way: 'goes back', leave: goBack },
  { way: 'opens another note', leave: openCookingNote },
  { way: 'opens the note of a link in an answer', leave: (home: Home) => tap(home, `${ANSWER} a`) },
  { way: 'opens the chat of an answer', leave: (home: Home) => tap(home, `${ANSWER} button`) },
  { way: 'puts the app away', leave: hideApp },
]

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('leaving a note', () => {
  it.each(LEAVING)('saves its edits when the person $way', async ({ leave }) => {
    const { core, home } = await openList()
    await ask(home)
    await editNote(home, EDITED)

    await leave(home)

    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])
    expect(document.querySelector('[role="alert"]')?.textContent).toBe('')
  })

  it('stays on the note and says why when its edits cannot be saved and the person opens another', async () => {
    const { core, home } = await openList()
    core.answerWrite.mockReturnValue({ error: NOTE_ERROR_CODE.BODY_UNWRITABLE })
    await editNote(home, UNWRITABLE)

    await openCookingNote(home)

    expect(isPageOpen(home)).toBe(true)
    expect(getOpenPath(home)).toBe(LIST)
    expect(readMarkdown(home)).toBe(UNWRITABLE)
    expect(document.querySelector('[role="alert"]')?.textContent).toContain('Note not saved')
  })

  it('makes a note removed elsewhere again with the edits of the person', async () => {
    const { core, home, removeList } = await openList()
    await editNote(home, EDITED)
    await removeList()
    core.answerWrite.mockReturnValueOnce(REMOVED)

    await goBack(home)

    expect(core.writes).toEqual([
      { path: LIST, body: EDITED, over: FIRST_READ },
      { path: LIST, body: EDITED, over: null },
    ])
    expect(isPageOpen(home)).toBe(false)
  })
})

describe('a save that runs while the screen of the vault is unmounted', () => {
  it('does not make a removed note again', async () => {
    const { core, home, removeList } = await openList()
    await editNote(home, EDITED)
    core.writeGate.close()
    await goBack(home)
    core.answerWrite.mockReturnValue(REMOVED)
    await removeList()

    home.unmount()
    core.writeGate.open()
    await flushPromises()

    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])
  })
})

describe('the app put away while a note is edited', () => {
  it('leaves the note open for more typing, which is saved too', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)
    await hideApp()
    expect(readMarkdown(home)).toBe(EDITED)

    await editNote(home, `${EDITED}tea\n`)
    await hideApp()

    expect(core.writes).toEqual([
      { path: LIST, body: EDITED, over: FIRST_READ },
      { path: LIST, body: `${EDITED}tea\n`, over: { prose: EDITED, hash: getWrittenHash(1) } },
    ])
  })

  it('saves the word the keyboard still composes', async () => {
    const { core, home } = await openList()
    await editNote(home, 'milk')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.writes).toEqual([{ path: LIST, body: 'milk, eggs', over: FIRST_READ }])
  })

  it('saves the composed word over the version it was typed in, not over the text of another device', async () => {
    const { core, home } = await openList()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')
    core.changeText(LIST, { body: 'milk\nbread\ntea\n', hash: 'elsewhere' })
    await flushPromises()
    expect(readMarkdown(home)).toBe('milk, eg\nbread\n')
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.writes).toEqual([
      { path: LIST, body: 'milk, eg\nbread\n', over: FIRST_READ },
      {
        path: LIST,
        body: EDITED,
        over: { prose: 'milk, eg\nbread\n', hash: getWrittenHash(1) },
      },
    ])
    await sendComposition(home, 'compositionend')
    expect(readMarkdown(home)).toBe(EDITED)
  })

  it('saves the line another device added before the first character of a composed word', async () => {
    const { core, home } = await openList()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    core.changeText(LIST, { body: 'milk\nbread\ntea\n', hash: 'elsewhere' })
    await flushPromises()
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.writes).toEqual([
      {
        path: LIST,
        body: 'milk, eggs\nbread\ntea\n',
        over: { prose: 'milk\nbread\ntea\n', hash: 'elsewhere' },
      },
    ])
    await sendComposition(home, 'compositionend')
    await vi.waitFor(() => expect(readMarkdown(home)).toBe('milk, eggs\nbread\ntea\n'))
  })
})

describe('a change from elsewhere while the note is edited', () => {
  it('leaves the text of the person in the note, which is written over the version it was read as', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)

    core.changeText(LIST, { body: 'oat milk\nbread\n', hash: 'elsewhere' })
    await flushPromises()

    expect(readMarkdown(home)).toBe(EDITED)
    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])
    expect(document.querySelector('[role="alert"]')?.textContent).toBe('')
    expect(isNoteEditable(home)).toBe(true)
  })
})

describe('a pause in typing', () => {
  async function openListWithTime() {
    vi.useFakeTimers({
      toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'performance'],
    })
    return openList(browserTimer)
  }

  it('saves the note, which stays open in editing', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, 'milk')
    await wait(PAUSE_MS - 100)
    await editNote(home, EDITED)
    await wait(PAUSE_MS - 100)
    expect(core.writes).toEqual([])

    await wait(100)

    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])
    expect(getOpenPath(home)).toBe(LIST)
    expect(isNoteEditable(home)).toBe(true)
  })

  it('is not needed for a save every five seconds of long typing', async () => {
    const { core, home } = await openListWithTime()
    let text = 'milk'
    for (let typed = 0; typed <= 10_000; typed += 500) {
      text += ' x'
      await editNote(home, text)
      await wait(500)
    }

    expect(core.writes).toHaveLength(2)
  })

  it('saves next what is typed during a save, one save at a time', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.writeGate.close()
    await wait(PAUSE_MS)
    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)
    expect(core.writes).toHaveLength(1)
    expect(readMarkdown(home)).toBe(`${EDITED}tea\n`)

    core.writeGate.open()
    await wait(0)

    expect(core.writes).toEqual([
      { path: LIST, body: EDITED, over: FIRST_READ },
      { path: LIST, body: `${EDITED}tea\n`, over: { prose: EDITED, hash: getWrittenHash(1) } },
    ])
  })

  it('saves a word the keyboard composes and leaves the word as it is', async () => {
    const { core, home } = await openListWithTime()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')
    await wait(PAUSE_MS)
    expect(core.writes.map((one) => one.body)).toEqual(['milk, eg\nbread\n'])

    core.changeText(LIST, { body: 'milk, eg\nbread\ntea\n', hash: 'elsewhere' })
    await wait(PAUSE_MS)
    expect(readMarkdown(home)).toBe('milk, eg\nbread\n')
    await composeLine(home, 0, 'milk, eggs')
    await sendComposition(home, 'compositionend')
    await wait(PAUSE_MS)

    expect(readMarkdown(home)).toBe('milk, eggs\nbread\ntea\n')
    expect(core.writes).toHaveLength(2)
    expect(core.writes[1]).toEqual({
      path: LIST,
      body: 'milk, eggs\nbread\ntea\n',
      over: { prose: 'milk, eg\nbread\ntea\n', hash: 'elsewhere' },
    })
  })

  it('leaves the text in the editor as it is when the core ends it with a line break', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, 'milk')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')

    await wait(PAUSE_MS)
    expect(core.writes.at(-1)?.body).toBe('milk, eg')
    const saved = getWrittenHash(core.writes.length)
    core.changeText(LIST, { body: 'milk, eg\n', hash: saved })
    await wait(0)

    expect(readMarkdown(home)).toBe('milk, eg')

    await composeLine(home, 0, 'milk, eggs')
    await sendComposition(home, 'compositionend')
    await wait(PAUSE_MS)

    expect(readMarkdown(home)).toBe('milk, eggs')
    expect(core.writes.at(-1)).toEqual({
      path: LIST,
      body: 'milk, eggs',
      over: { prose: 'milk, eg', hash: saved },
    })
  })

  it('does not make a note removed elsewhere again, and going back does', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.answerWrite.mockReturnValueOnce(REMOVED).mockReturnValueOnce(REMOVED)

    await wait(PAUSE_MS)

    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])
    expect(readMarkdown(home)).toBe(EDITED)
    expect(getAlert()).toBe('')

    await goBack(home)
    expect(core.writes.slice(1)).toEqual([
      { path: LIST, body: EDITED, over: FIRST_READ },
      { path: LIST, body: EDITED, over: null },
    ])
  })

  it('saves a note renamed elsewhere at its new path alone, once the rename is known', async () => {
    const { core, home, renameList } = await openListWithTime()
    await editNote(home, EDITED)
    core.answerWrite.mockReturnValueOnce(REMOVED)
    await wait(PAUSE_MS)
    expect(core.writes).toEqual([{ path: LIST, body: EDITED, over: FIRST_READ }])

    await renameList('Food.md')
    await wait(PAUSE_MS)

    expect(core.writes.slice(1)).toEqual([{ path: 'Food.md', body: EDITED, over: FIRST_READ }])
  })

  it('shows no message when the text cannot be saved, and going back says why', async () => {
    const { core, home } = await openListWithTime()
    core.answerWrite.mockReturnValue({ error: NOTE_ERROR_CODE.BODY_UNWRITABLE })
    await editNote(home, UNWRITABLE)

    await wait(PAUSE_MS)

    expect(getAlert()).toBe('')
    await goBack(home)
    expect(getAlert()).toContain('Note not saved')
  })

  it('writes once over a change from elsewhere during a save, and then over its own save', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.writeGate.close()
    await wait(PAUSE_MS)
    core.changeText(LIST, { body: EDITED, hash: getWrittenHash(1) })
    core.writeGate.open()
    await wait(PAUSE_MS)
    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)

    expect(core.writes).toEqual([
      { path: LIST, body: EDITED, over: FIRST_READ },
      { path: LIST, body: `${EDITED}tea\n`, over: { prose: EDITED, hash: getWrittenHash(1) } },
    ])
  })

  it('writes over the text of a save whose answer is lost', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.answerWrite.mockImplementationOnce(() => {
      throw createLostConnection('the connection was lost')
    })
    core.setText(LIST, { body: EDITED, hash: getWrittenHash(1) })
    await wait(PAUSE_MS)
    expect(getAlert()).toBe('')

    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)

    expect(core.writes.at(-1)).toEqual({
      path: LIST,
      body: `${EDITED}tea\n`,
      over: { prose: EDITED, hash: getWrittenHash(1) },
    })
  })

  it('writes nothing once the screen of the vault is gone', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)

    home.unmount()
    await wait(10_000)

    expect(core.writes).toEqual([])
  })
})
