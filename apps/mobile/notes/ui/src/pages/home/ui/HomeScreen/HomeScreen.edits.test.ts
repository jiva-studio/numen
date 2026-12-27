/**
 * The edits of the open note as the person leaves it in each way the home screen has, and as the note changes
 * elsewhere, over the real note client and a core in memory.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { browserTimer, type Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createVaultFile } from '@/entities/file'
import { createNoteApi } from '@/entities/note'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createNoteCore } from '@/shared/testing/noteCore'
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
const REFUSED = '---\nmilk, eggs\n'
const ANSWER = '.home-foot [role="status"]'

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }

const plugins = await startNoteEditor()

const linking: typeof agent = {
  ...agent,
  ask: () => Promise.resolve(asValue({ text: 'See [[Cooking]]' })),
}

async function openList(timer = NO_TIMER) {
  const core = createNoteCore(TEXTS)
  const phone = createStoryPhone({ health: [] })
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: { id: 'home', name: 'Home' },
      notes: createNoteApi(core.clients.notes),
      files: {
        ...phone.files,
        listVaultFiles: () =>
          Promise.resolve(core.listPaths().map((path) => createVaultFile(path, true, false))),
      },
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
      },
      identity: phone.identity,
      watchVault: core.watch,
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
  return { core, home }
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

    expect(core.getText(LIST)).toBe(EDITED)
    expect(core.getText(COOKING)).toBe(TEXTS[COOKING])
    expect(document.querySelector('[role="alert"]')?.textContent).toBe('')
  })

  it('stays on the note and says why when its edits cannot be saved and the person opens another', async () => {
    const { core, home } = await openList()
    await editNote(home, REFUSED)

    await openCookingNote(home)

    expect(isPageOpen(home)).toBe(true)
    expect(getOpenPath(home)).toBe(LIST)
    expect(readMarkdown(home)).toBe(REFUSED)
    expect(document.querySelector('[role="alert"]')?.textContent).toContain('Note not saved')
    expect(core.getText(LIST)).toBe(TEXTS[LIST])
  })

  it('makes a note removed elsewhere again with the edits of the person', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)
    core.removeNote(LIST)
    await flushPromises()

    await goBack(home)

    expect(core.getText(LIST)).toBe(EDITED)
    expect(isPageOpen(home)).toBe(false)
  })
})

describe('a save that runs while the screen of the vault is unmounted', () => {
  it('does not make a removed note again', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)
    core.writeGate.close()
    await goBack(home)
    core.removeNote(LIST)

    home.unmount()
    core.writeGate.open()
    await flushPromises()

    expect(core.written).toEqual([])
    expect(core.getText(LIST)).toBeUndefined()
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

    expect(core.getText(LIST)).toBe(`${EDITED}tea\n`)
  })

  it('saves the word the keyboard still composes', async () => {
    const { core, home } = await openList()
    await editNote(home, 'milk')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.getText(LIST)).toBe('milk, eggs\n')
  })

  it('saves the composed word and keeps the text of another device in a conflict copy', async () => {
    const { core, home } = await openList()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')
    core.changeNote(LIST, 'milk\nbread\ntea\n')
    await flushPromises()
    expect(readMarkdown(home)).toBe('milk, eg\nbread\n')
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.getText(LIST)).toBe(EDITED)
    expect(core.getCopies(LIST)).toEqual(['milk\nbread\ntea\n'])
    await sendComposition(home, 'compositionend')
    expect(readMarkdown(home)).toBe(EDITED)
  })

  it('saves the line another device added before the first character of a composed word', async () => {
    const { core, home } = await openList()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    core.changeNote(LIST, 'milk\nbread\ntea\n')
    await flushPromises()
    await composeLine(home, 0, 'milk, eggs')

    await hideApp()

    expect(core.getText(LIST)).toBe('milk, eggs\nbread\ntea\n')
    expect(core.getCopies(LIST)).toEqual([])
    await sendComposition(home, 'compositionend')
    await vi.waitFor(() => expect(readMarkdown(home)).toBe('milk, eggs\nbread\ntea\n'))
  })
})

describe('a change from elsewhere while the note is edited', () => {
  it('leaves the text of the person in the note and goes to a conflict copy', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)

    core.changeNote(LIST, 'oat milk\nbread\n')
    await flushPromises()

    expect(readMarkdown(home)).toBe(EDITED)
    expect(core.getText(LIST)).toBe(EDITED)
    expect(core.getCopies(LIST)).toEqual(['oat milk\nbread\n'])
    expect(document.querySelector('[role="alert"]')?.textContent).toBe('')
    expect(isNoteEditable(home)).toBe(true)
  })

  it('makes no conflict copy when it is the text of the person', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)

    core.changeNote(LIST, EDITED)
    await flushPromises()
    await goBack(home)

    expect(core.getText(LIST)).toBe(EDITED)
    expect(core.getCopies(LIST)).toEqual([])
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
    expect(core.written).toEqual([])

    await wait(100)

    expect(core.getText(LIST)).toBe(EDITED)
    expect(core.written).toEqual([LIST])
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

    expect(core.written).toEqual([LIST, LIST])
  })

  it('saves next what is typed during a save, one save at a time', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.writeGate.close()
    await wait(PAUSE_MS)
    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)
    expect(core.writeGate.getWaitingCount()).toBe(1)
    expect(readMarkdown(home)).toBe(`${EDITED}tea\n`)

    core.writeGate.open()
    await wait(0)

    expect(core.getText(LIST)).toBe(`${EDITED}tea\n`)
    expect(core.written).toEqual([LIST, LIST])
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('saves a word the keyboard composes and leaves the word as it is', async () => {
    const { core, home } = await openListWithTime()
    await tap(home, '[data-testid="edit"]')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')
    await wait(PAUSE_MS)
    expect(core.getText(LIST)).toBe('milk, eg\nbread\n')

    core.changeNote(LIST, 'milk, eg\nbread\ntea\n')
    await wait(PAUSE_MS)
    expect(readMarkdown(home)).toBe('milk, eg\nbread\n')
    await composeLine(home, 0, 'milk, eggs')
    await sendComposition(home, 'compositionend')
    await wait(PAUSE_MS)

    expect(readMarkdown(home)).toBe('milk, eggs\nbread\ntea\n')
    expect(core.getText(LIST)).toBe('milk, eggs\nbread\ntea\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('leaves the text and the caret as they are when the core ends the text with a line break', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, 'milk')
    await sendComposition(home, 'compositionstart')
    await composeLine(home, 0, 'milk, eg')

    await wait(PAUSE_MS)

    expect(core.getText(LIST)).toBe('milk, eg\n')
    expect(readMarkdown(home)).toBe('milk, eg')
    const selection = document.getSelection()
    expect(selection?.anchorNode?.textContent).toBe('milk, eg')
    expect(selection?.anchorOffset).toBe('milk, eg'.length)

    await composeLine(home, 0, 'milk, eggs')
    await sendComposition(home, 'compositionend')
    await wait(PAUSE_MS)

    expect(readMarkdown(home)).toBe('milk, eggs')
    expect(core.getText(LIST)).toBe('milk, eggs\n')
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('does not make a note removed elsewhere again, and going back does', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.removeNote(LIST, false)

    await wait(PAUSE_MS)

    expect(core.getText(LIST)).toBeUndefined()
    expect(readMarkdown(home)).toBe(EDITED)
    expect(getAlert()).toBe('')

    await goBack(home)
    expect(core.getText(LIST)).toBe(EDITED)
  })

  it('saves a note renamed elsewhere at its new path alone, once the rename is known', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    const tellRename = core.renameNote(LIST, 'Food.md')
    await wait(PAUSE_MS)
    expect(core.listPaths()).toEqual([COOKING, 'Food.md'])
    expect(core.getText('Food.md')).toBe(TEXTS[LIST])

    tellRename()
    await wait(PAUSE_MS)

    expect(core.listPaths()).toEqual([COOKING, 'Food.md'])
    expect(core.getText('Food.md')).toBe(EDITED)
  })

  it('shows no message when the text cannot be saved, and going back says why', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, REFUSED)

    await wait(PAUSE_MS)

    expect(getAlert()).toBe('')
    expect(core.getText(LIST)).toBe(TEXTS[LIST])
    await goBack(home)
    expect(getAlert()).toContain('Note not saved')
  })

  it('makes one conflict copy of a change from elsewhere during a save', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.writeGate.close()
    await wait(PAUSE_MS)
    core.changeNote(LIST, 'oat milk\n')
    core.writeGate.open()
    await wait(PAUSE_MS)
    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)

    expect(core.getText(LIST)).toBe(`${EDITED}tea\n`)
    expect(core.getCopies(LIST)).toEqual(['oat milk\n'])
  })

  it('makes no conflict copy of the text of the person when the answer of a save is lost', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)
    core.loseNextAnswer()
    await wait(PAUSE_MS)
    expect(getAlert()).toBe('')

    await editNote(home, `${EDITED}tea\n`)
    await wait(PAUSE_MS)

    expect(core.getText(LIST)).toBe(`${EDITED}tea\n`)
    expect(core.getCopies(LIST)).toEqual([])
  })

  it('writes nothing once the screen of the vault is gone', async () => {
    const { core, home } = await openListWithTime()
    await editNote(home, EDITED)

    home.unmount()
    await wait(10_000)

    expect(core.written).toEqual([])
  })
})
