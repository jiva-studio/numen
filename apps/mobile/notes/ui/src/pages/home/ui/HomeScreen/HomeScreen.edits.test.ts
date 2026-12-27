/**
 * The edits of the open note as the person leaves it in each way the home screen has, and as the note changes
 * elsewhere, over the real note client and a core in memory.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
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

async function openList() {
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
        timer: NO_TIMER,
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

const LEAVING = [
  { way: 'goes back', leave: goBack },
  { way: 'opens another note', leave: openCookingNote },
  { way: 'opens the note of a link in an answer', leave: (home: Home) => tap(home, `${ANSWER} a`) },
  { way: 'opens the chat of an answer', leave: (home: Home) => tap(home, `${ANSWER} button`) },
  { way: 'puts the app away', leave: hideApp },
]

afterEach(() => {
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

  it.each(LEAVING)('writes nothing when it has no edits and the person $way', async ({ leave }) => {
    const { core, home } = await openList()
    await ask(home)
    await tap(home, '[data-testid="edit"]')

    await leave(home)

    expect(core.written).toEqual([])
  })

  it('shows the views once the edits are saved', async () => {
    const { home } = await openList()
    await editNote(home, EDITED)
    expect(isPageOpen(home)).toBe(true)

    await goBack(home)

    expect(isPageOpen(home)).toBe(false)
  })

  it.each(LEAVING.slice(0, 4))(
    'stays on the note and says why when its edits cannot be saved and the person $way',
    async ({ leave }) => {
      const { core, home } = await openList()
      await ask(home)
      await editNote(home, REFUSED)

      await leave(home)

      expect(isPageOpen(home)).toBe(true)
      expect(getOpenPath(home)).toBe(LIST)
      expect(readMarkdown(home)).toBe(REFUSED)
      expect(document.querySelector('[role="alert"]')?.textContent).toContain('Note not saved')
      expect(core.getText(LIST)).toBe(TEXTS[LIST])
    },
  )

  it('writes the edits once and opens the last requested note after several taps', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)
    core.writeGate.close()
    await goBack(home)
    await goBack(home)
    expect(isPageOpen(home)).toBe(true)

    await openCookingNote(home)
    core.writeGate.open()
    await flushPromises()

    expect(core.written).toEqual([LIST])
    expect(isPageOpen(home)).toBe(true)
    expect(getOpenPath(home)).toBe(COOKING)
  })

  it('saves what is typed while the edits are being written', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)
    core.writeGate.close()
    await goBack(home)

    await editNote(home, `${EDITED}tea\n`)
    core.writeGate.open()
    await flushPromises()

    expect(core.getText(LIST)).toBe(`${EDITED}tea\n`)
    expect(isPageOpen(home)).toBe(false)
  })

  it('goes back once the text can be saved', async () => {
    const { core, home } = await openList()
    await editNote(home, REFUSED)
    await goBack(home)
    expect(isPageOpen(home)).toBe(true)

    await editNote(home, EDITED)
    await goBack(home)

    expect(isPageOpen(home)).toBe(false)
    expect(core.getText(LIST)).toBe(EDITED)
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

  it('writes nothing once the screen of the vault is gone, since the core shows another vault by then', async () => {
    const { core, home } = await openList()
    await editNote(home, EDITED)

    home.unmount()
    await flushPromises()

    expect(core.written).toEqual([])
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
