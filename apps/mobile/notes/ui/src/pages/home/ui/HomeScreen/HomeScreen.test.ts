/**
 * The home screen over a core held in memory: the made-up notebook vault, its notes and files read through the real
 * note and file clients, and the chats with an agent that answers from a few rules.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf'
import { acp } from '@numen/plugin-sdk/contracts'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { flushPromises, mount } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import { getNow } from '@numen/ui'
import { createCoreTransport } from '@numen/core-client/testing'
import { createVaultFile } from '@/entities/file'
import { createIdentityApi } from '@/entities/identity'
import { createFileTextApi } from '@/features/file-text'
import { createAgentClients, createFileTextClients } from '@/shared/api/clients'
import { asFailure, asValue } from '@numen/result'
import { createHistoryChanges, type HistoryWrite } from '@/shared/testing/historyWire'
import {
  createScriptedIdentityRpc,
  createWireIdentity,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createVaultStream } from '@/shared/testing/vaultStream'
import { createAgentApi, type Agent } from '@/features/agent-chat'
import {
  COMPUTE_LIMIT,
  EMPTY_VAULTS,
  SUBSCRIPTION_NEEDED,
  SYNC_FAILURE,
  agent,
  createStoryPhone,
  type StoryTrouble,
} from '@/testing/home'
import {
  editNote,
  followNoteLink,
  getScrollers,
  readDrawnText,
  readMarkdown,
  startNoteEditor,
} from '@/testing/noteEditor'
import { createStoryUsage } from '@/testing/usage'
import HomeScreen from './HomeScreen.vue'

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
/** A timer whose wait has always passed, so a search is asked as soon as it is typed. */
const AT_ONCE: Timer = {
  start: (run) => {
    run()
    return 0
  },
  stop: () => undefined,
}
const NO_KEYBOARD = { getInset: () => 0, watch: () => () => undefined }

const plugins = await startNoteEditor()

type Question = Parameters<Agent['ask']>[0]

const createListeningAgent = (asked: Question[]): typeof agent => ({
  ...agent,
  ask: (question, show) => {
    asked.push(question)
    return agent.ask(question, show)
  },
})

async function mountHome(
  props: Record<string, unknown> = {},
  phone = createStoryPhone(),
  timer: Timer = NO_TIMER,
) {
  const storage = createMemoryStorage()
  const home = mount(HomeScreen, {
    attachTo: document.body,
    props: {
      vault: phone.getVault(),
      notes: phone.notes,
      files: phone.files,
      menu: {
        vaults: phone.vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
      identity: phone.identity,
      watchVault: phone.watch,
      agent,
      plugins,
      device: { timer, keyboard: NO_KEYBOARD, storage },
      ...props,
    },
    slots: {
      plex: '<p>the plex</p>',
      sync: `<template #sync="{ stack }">
        <button type="button" data-testid="sync-screen" :data-page="stack.top.value" @click="stack.back">Settings</button>
      </template>`,
    },
  })
  await flushPromises()
  return Object.assign(home, { storage })
}

type Home = Awaited<ReturnType<typeof mountHome>>

const readRecent = (home: Home): unknown =>
  JSON.parse(home.storage.getItem('numen.recent.notebook') ?? '[]')

const isCurrent = (home: Home, name: string) =>
  home.get(`section[aria-label="${name}"]`).attributes('inert') === undefined

async function tap(home: Home, selector: string): Promise<void> {
  await home.get(selector).trigger('click')
  await flushPromises()
}

async function search(home: Home, query: string): Promise<void> {
  await tap(home, 'button[aria-label="Search Notebook"]')
  await home.get('.bar-input__input').setValue(query)
  await flushPromises()
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('a dictation left behind', () => {
  const record = async (home: Home) => {
    await home.setProps({
      device: {
        timer: NO_TIMER,
        keyboard: NO_KEYBOARD,
        storage: home.storage,
        dictation: { isRecording: true, isFinishing: false },
      },
    })
    expect(home.emitted('record')).toBeUndefined()
  }

  it('ends when a tap outside the message closes it', async () => {
    const home = await mountHome()
    await tap(home, '.message-field__agent')
    await record(home)
    await tap(home, '.home-foot__veil')
    expect(home.emitted('record')).toEqual([['stop']])
  })

  it('ends when the person goes back from a chat', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Chats"]')
    await tap(home, '.chats-view__row')
    await record(home)
    await tap(home, '.message-field [aria-label="Back"]')
    expect(home.emitted('record')).toEqual([['stop']])
  })
})

describe('the home screen', () => {
  it('opens on the plex centered on the note the vault opens with, and the capsule switches to the notes', async () => {
    const home = await mountHome()
    expect(isCurrent(home, 'Plex')).toBe(true)
    expect(home.emitted('focus')).toEqual([['Home.md']])

    await tap(home, 'button[aria-label="Notes"]')

    expect(isCurrent(home, 'Notes')).toBe(true)
    expect(isCurrent(home, 'Plex')).toBe(false)
  })

  it('opens a note from its row over the views, follows its links, and goes back', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notes"]')

    await tap(
      home,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Reading/The Design of Everyday Things.md"]',
    )
    expect(isCurrent(home, 'Page')).toBe(true)
    expect(readDrawnText(home).split('\n')[0]).toBe('The Design of Everyday Things')
    expect(home.emitted('focus')).toEqual([
      ['Home.md'],
      ['Reading/The Design of Everyday Things.md'],
    ])

    await followNoteLink(home, 'Offline sync design')
    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(
      'Projects/Offline sync design.md',
    )

    await tap(home, '[data-testid="back"]')
    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(
      'Reading/The Design of Everyday Things.md',
    )
    await tap(home, '[data-testid="back"]')
    expect(isCurrent(home, 'Views')).toBe(true)
  })

  it('opens the note of a link at its top after the note before it was scrolled', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notes"]')
    await tap(
      home,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Reading/The Design of Everyday Things.md"]',
    )
    for (const element of getScrollers(home)) element.scrollTop = 300

    await followNoteLink(home, 'Offline sync design')

    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(
      'Projects/Offline sync design.md',
    )
    expect(new Set(getScrollers(home).map((element) => element.scrollTop))).toEqual(new Set([0]))
  })

  it('shows the partial transcript and offers a retry after transcription stops', async () => {
    const path = 'Talks/Spring tide.mp3'
    const phone = createStoryPhone()
    let isWhole = false
    const home = await mountHome(
      {
        files: {
          ...phone.files,
          listVaultFiles: () => Promise.resolve([createVaultFile(path, false, false)]),
          text: {
            ...phone.files.text,
            readTranscript: async () =>
              asValue({ text: isWhole ? 'The whole talk.' : 'The first part.', isWhole }),
            async *watchTranscription() {
              yield asValue(false)
            },
            transcribe: async () => {
              isWhole = true
              return asValue(null)
            },
          },
        },
      },
      phone,
    )
    await tap(home, 'button[aria-label="Notes"]')
    await tap(home, '[data-testid="file-row"][data-path="Talks/Spring tide.mp3"]')
    const page = home.get('[data-testid="file-text-page"]')
    expect(page.get('[role="alert"]').text()).toBe('Transcription stopped.')
    expect(page.text()).toContain('The first part.')
    expect(page.get('button').text()).toBe('Transcribe again')
    await tap(home, '[data-testid="file-text-page"] button')
    expect(page.text()).toContain('The whole talk.')
    expect(page.find('button').exists()).toBe(false)
    home.unmount()
  })

  it('transcribes a vault recording and shows the live text on its page', async () => {
    const path = 'Talks/Spring tide.mp3'
    const commands: Array<{ command: string; path: string; pluginId: string }> = []
    let refresh: () => void = () => undefined
    let isReady = false
    const timer: Timer = {
      start: (run) => {
        refresh = run
        return 1
      },
      stop: () => undefined,
    }
    const fileText = createFileTextApi(
      createFileTextClients(
        createCoreTransport({
          pluginCommands: {
            runPluginCommand: (request) => {
              commands.push({
                command: request.command,
                path: request.path,
                pluginId: request.pluginId,
              })
              return {}
            },
          },
          windowService: {
            async *watchTasks(request, context) {
              yield {
                textSubject: request.textSubject,
                tasks: commands.length ? [{ id: 'transcription' }] : [],
              }
              await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
            },
          },
          texts: {
            readLiveText: (request) =>
              isReady && request.path === path
                ? {
                    version: { kind: 'transcript' },
                    segments: [{ text: 'The moon pulls the sea.' }],
                  }
                : {},
          },
        }),
      ),
    )
    const phone = createStoryPhone()
    const home = await mountHome(
      {
        files: {
          ...phone.files,
          text: fileText,
          listVaultFiles: () => Promise.resolve([createVaultFile(path, false, false)]),
        },
        device: { timer, keyboard: NO_KEYBOARD, storage: createMemoryStorage() },
      },
      phone,
    )
    await tap(home, 'button[aria-label="Notes"]')
    await tap(home, '[data-testid="file-row"][data-path="Talks/Spring tide.mp3"]')
    expect(home.get('[data-testid="file-text-page"] h1').text()).toBe('Spring tide.mp3')

    await tap(home, '[data-testid="file-text-page"] button')
    expect(commands).toStrictEqual([{ command: 'app:file.createText', path, pluginId: '' }])
    expect(home.get('[data-testid="file-text-page"] [role="status"]').text()).toContain('requested')
    isReady = true
    refresh()
    await flushPromises()

    expect(home.get('[data-testid="file-text-page"]').text()).toContain('The moon pulls the sea.')
    await tap(home, '[data-testid="back"]')
    expect(isCurrent(home, 'Views')).toBe(true)
    home.unmount()
  })

  it('shows the text the agent wrote into the open note without leaving it', async () => {
    const phone = createStoryPhone()
    const stream = createVaultStream()
    const home = await mountHome({ watchVault: stream.watch }, phone)
    await tap(home, 'button[aria-label="Notes"]')
    await tap(
      home,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Reading/The Design of Everyday Things.md"]',
    )

    await phone.clients.notes.writeNote({
      path: 'Reading/The Design of Everyday Things.md',
      body: '# The Design of Everyday Things\nA door that needs a sign is a badly designed door.',
    })
    stream.send({ paths: ['Reading/The Design of Everyday Things.md'] })
    await flushPromises()

    expect(readDrawnText(home)).toContain('A door that needs a sign is a badly designed door.')
  })

  it('lists the note it opened under Recent', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notes"]')
    await tap(
      home,
      '[data-testid="note-list"] [data-testid="file-row"][data-path="Recipes/Shakshuka.md"]',
    )
    await tap(home, '[data-testid="back"]')

    const recent = home.get('section[aria-label="Recent"]')
    expect(
      recent.findAll('[data-testid="file-row"]').map((row) => row.attributes('data-path')),
    ).toStrictEqual(['Recipes/Shakshuka.md'])
  })

  it('offers no new note in a search of the notes', async () => {
    const home = await mountHome({}, createStoryPhone(), AT_ONCE)
    await tap(home, 'button[aria-label="Notes"]')
    await search(home, 'Seed trays')

    expect(home.find('[data-testid="create-note"]').exists()).toBe(false)
  })

  it('makes a note from Create note of the notes, closes the search and puts the note first in Recent, unopened', async () => {
    const phone = createStoryPhone()
    const home = await mountHome({}, phone, AT_ONCE)
    await tap(home, 'button[aria-label="Notes"]')
    await tap(home, '.notes-view button[aria-label="Create note"]')
    await home.get('.bar-input__input').setValue('Seed trays')
    await flushPromises()

    await tap(home, '.notes-view [data-testid="create-note"]')

    expect(phone.getEntries().find((entry) => entry.path === 'Seed trays.md')).toBeDefined()
    expect(readRecent(home)).toStrictEqual(['Seed trays.md'])
    expect(home.get<HTMLInputElement>('.bar-input__input').element.value).toBe('')
    expect(isCurrent(home, 'Views')).toBe(true)
    expect(home.emitted('focus')).toEqual([['Home.md']])
  })

  it('gives Plex an empty focus in a vault with no notes, and says in the notes that it has none', async () => {
    const home = await mountHome({}, createStoryPhone({}, EMPTY_VAULTS))
    await tap(home, 'button[aria-label="Notes"]')

    expect(home.emitted('focus')).toEqual([['']])
    expect(home.get('[data-testid="notes-empty"]').text()).toContain('No notes in this vault')
  })

  it('makes the first note of an empty vault from Create note of the notes, which asks its title in the search', async () => {
    const phone = createStoryPhone({}, EMPTY_VAULTS)
    const home = await mountHome({}, phone, AT_ONCE)
    await tap(home, 'button[aria-label="Notes"]')

    await tap(home, '[data-testid="notes-empty"] button')
    expect(home.get('.bar-input button[aria-label="Back"]').attributes('aria-expanded')).toBe(
      'true',
    )
    await home.get('.bar-input__input').setValue('First steps')
    await flushPromises()
    await tap(home, '.notes-view [data-testid="create-note"]')

    expect(phone.getEntries().map((entry) => entry.path)).toStrictEqual(['First steps.md'])
    expect(home.find('[data-testid="notes-empty"]').exists()).toBe(false)
    expect(
      home
        .get('[data-testid="note-list"]')
        .findAll('[data-testid="file-row"]')
        .map((row) => row.attributes('data-path')),
    ).toStrictEqual(['First steps.md'])
  })

  it('asks the title of a new note in the search when Plex asks for one', async () => {
    const home = await mountHome({}, createStoryPhone({}, EMPTY_VAULTS))

    await home.setProps({ requested: { isNewNote: true } })
    await flushPromises()

    expect(home.get('.bar-input button[aria-label="Back"]').attributes('aria-expanded')).toBe(
      'true',
    )
  })

  it('offers no note named after a note the vault has', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notes"]')
    await search(home, 'atlas')

    expect(home.find('[data-testid="create-note"]').exists()).toBe(false)
  })

  it('finds the notes whose text holds the query after those whose title does, in Notes and on the plex', async () => {
    const device = { timer: AT_ONCE, keyboard: NO_KEYBOARD, storage: createMemoryStorage() }
    const home = await mountHome({ device })
    const listPaths = (selector: string) =>
      home.findAll(selector).map((row) => row.attributes('data-path') ?? row.text())

    await search(home, 'anna')
    expect(listPaths('.home-foot .list-row__title')).toStrictEqual([
      'Anna Weber',
      'Atlas',
      'Offline sync design',
      'Atlas decisions',
      'Launch checklist',
      'Field interviews',
      'Hiring',
      'Q1 plan',
      'Atlas weekly 12 Jan',
      '1-1 with Anna',
      '2027-01-14',
      'The Design of Everyday Things',
    ])
    expect(home.get('.home-foot [data-testid="create-note"]').text()).toBe('Create note “anna”')
    expect(home.get('.home-foot .search-results').text()).toContain('Anna was right')

    await tap(home, 'button[aria-label="Notes"]')
    expect(listPaths('[data-testid="note-list"] [data-testid="file-row"]')).toStrictEqual([
      'People/Anna Weber.md',
      'Projects/Atlas.md',
      'Projects/Offline sync design.md',
      'Projects/Atlas decisions.md',
      'Projects/Launch checklist.md',
      'Projects/Field interviews.md',
      'Projects/Hiring.md',
      'Meetings/Q1 plan.md',
      'Meetings/Atlas weekly 12 Jan.md',
      'Meetings/1-1 with Anna.md',
      'Journal/2027-01-14.md',
      'Reading/The Design of Everyday Things.md',
    ])

    expect(
      home.get('[data-testid="file-row"][data-path="Journal/2027-01-14.md"]').text(),
    ).toContain('Anna was right')

    await home.get('.bar-input__input').setValue('offline badge')
    await flushPromises()
    expect(listPaths('[data-testid="note-list"] [data-testid="file-row"]')).toStrictEqual([
      'Projects/Launch checklist.md',
      'Meetings/Atlas weekly 12 Jan.md',
      'Journal/2027-01-14.md',
    ])
  })

  it('searches the open query again when sync changes the vault, listing what now matches', async () => {
    const phone = createStoryPhone()
    const stream = createVaultStream()
    const home = await mountHome({ watchVault: stream.watch }, phone, AT_ONCE)
    const listPaths = () =>
      home
        .findAll('[data-testid="note-list"] [data-testid="file-row"]')
        .map((row) => row.attributes('data-path'))
    await tap(home, 'button[aria-label="Notes"]')
    await search(home, 'harissa')
    expect(listPaths()).toStrictEqual(['Recipes/Shakshuka.md'])

    await phone.clients.notes.createNote({ title: 'Pantry' })
    await phone.clients.notes.writeNote({
      path: 'Pantry.md',
      body: '# Pantry\nHarissa, cumin and smoked paprika on the top shelf.',
    })
    await phone.clients.notes.writeNote({
      path: 'Recipes/Shakshuka.md',
      body: '# Shakshuka\nPeppers, tomatoes and eggs in one pan.',
    })
    stream.send({ paths: ['Pantry.md', 'Recipes/Shakshuka.md'] })
    await flushPromises()

    expect(listPaths()).toStrictEqual(['Pantry.md'])
    expect(home.get('[data-testid="file-row"][data-path="Pantry.md"]').text()).toContain(
      'smoked paprika on the top shelf',
    )
  })

  it('makes a note from a search on the plex as the child of the note the plex shows, in two steps', async () => {
    const phone = createStoryPhone()
    const home = await mountHome({ plexPath: 'Projects/Atlas.md' }, phone, AT_ONCE)
    await search(home, 'Seed trays')

    await tap(home, '.home-foot [data-testid="create-note"]')
    expect(phone.getEntries().some((entry) => entry.path === 'Seed trays.md')).toBe(false)
    expect(document.activeElement).toBe(home.get('[data-testid="create-parent"]').element)
    expect(home.get('[data-testid="create-child"]').text()).toContain(
      'Create “Seed trays” as a child of “Atlas”',
    )

    await tap(home, '[data-testid="create-child"]')

    expect(
      phone.getEntries().find((entry) => entry.path === 'Seed trays.md')?.parents,
    ).toStrictEqual(['Projects/Atlas.md'])
    expect(readRecent(home)).toStrictEqual(['Seed trays.md'])
    expect(home.find('[data-testid="create-child"]').exists()).toBe(false)
    expect(home.emitted('focus')).toEqual([['Home.md']])
  })

  it('links a note made on the plex to the note the vault opens with until the plex names one', async () => {
    const phone = createStoryPhone()
    const home = await mountHome({}, phone, AT_ONCE)
    await search(home, 'Seed trays')

    await tap(home, '.home-foot [data-testid="create-note"]')
    await tap(home, '[data-testid="create-jump"]')

    expect(phone.getEntries().find((entry) => entry.path === 'Seed trays.md')?.jumps).toStrictEqual(
      ['Home.md'],
    )
  })

  it('opens a note another part of the app asks for', async () => {
    const home = await mountHome()
    await home.setProps({ requested: { path: 'Recipes/Shakshuka.md' } })
    await flushPromises()
    expect(readDrawnText(home).split('\n')[0]).toBe('Shakshuka')
  })

  it('opens the settings from the sheet of vaults as a page that closes itself', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="open-settings"]')
      ?.click()
    await flushPromises()

    expect(isCurrent(home, 'Page')).toBe(true)
    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('root')
    expect(home.find('[data-testid="back"]').exists()).toBe(false)
    await tap(home, '[data-testid="sync-screen"]')
    expect(home.find('[data-testid="sync-screen"]').exists()).toBe(false)
  })

  it('opens the Account page from "Turn on sync" on a phone without an identity', async () => {
    const identity = createIdentityApi(createScriptedIdentityRpc({ getIdentity: () => ({}) }))
    const home = await mountHome({ identity })
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    document
      .querySelector<HTMLButtonElement>('[role="dialog"] [data-testid="turn-on-sync"]')
      ?.click()
    await flushPromises()

    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('account')
  })

  it('shows the used allowance as text and opens settings with the gear', async () => {
    const phone = createStoryPhone()
    const usage = createStoryUsage(() => ({ percent: 90, resetsAt: '2027-01-13T12:00:00Z' }))
    const menu = {
      vaults: phone.vaults,
      health: phone.health,
      usage: usage.api,
      subscription: phone.subscription,
    }
    const home = await mountHome({ menu }, phone)
    expect(usage.countReads()).toBe(0)
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    expect(usage.countReads()).toBe(1)
    const summary = document.querySelector<HTMLElement>(
      '[role="dialog"] [data-testid="account-summary"]',
    )
    expect(summary?.textContent).toContain('90% used')
    expect(summary?.closest('button, [role="button"]')).toBeNull()
    summary?.click()
    await flushPromises()
    expect(document.querySelector('[role="dialog"]')).not.toBeNull()

    document.querySelector<HTMLButtonElement>('[data-testid="open-settings"]')?.click()
    await flushPromises()

    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('root')
  })

  it('shows no allowance in the sheet of vaults while its usage is not known', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Notebook, switch vault"]')

    expect(document.querySelector('[role="dialog"] [data-testid="open-settings"]')).not.toBeNull()
    expect(document.querySelector('[data-testid="account-summary"]')?.textContent).not.toContain(
      'used',
    )
  })

  it('answers a message sent from the views above the bar, and the answer opens its chat', async () => {
    const home = await mountHome({ message: 'Add review Anna’s badge mockups' })
    await home.get('.message-field__agent').trigger('click')
    await home.get('.message-field__agent').trigger('click')
    await flushPromises()

    expect(home.get('[role="status"]').text()).toContain('Review Anna’s badge mockups')
    expect(isCurrent(home, 'Page')).toBe(false)
    await tap(home, OPEN_CHAT)
    expect(isCurrent(home, 'Page')).toBe(true)
    expect(home.get('section[aria-label="Page"]').text()).toContain(
      'Add review Anna’s badge mockups',
    )
  })

  it('shows the pending answer above the Plex controls', async () => {
    const home = await mountHome({
      message: 'Water the beans',
      agent: { ...agent, ask: () => new Promise(() => undefined) },
    })
    await home.get('.message-field__agent').trigger('click')
    await home.get('.message-field__agent').trigger('click')
    await flushPromises()

    const foot = home.get('.home-foot')
    expect(foot.get('[role="status"]').text()).toContain('Waiting for an answer…')
    expect(isCurrent(home, 'Plex')).toBe(true)
  })

  it('keeps the previous reply and the new message in the card while the answer grows', async () => {
    const archive = chathistorytest.createMemoryArchive(getNow)
    let finish: () => void = () => undefined
    const home = await mountHome({
      agent: {
        ...agent,
        createChatHistory: () => archive,
        ask: async (question, show) => {
          if (question.text === 'What to plant?') return asValue({ text: 'Peas' })
          show({ step: '', text: 'In March', isRunning: true })
          await new Promise<void>((resolve) => (finish = resolve))
          return asValue({ text: 'In March or April' })
        },
      } satisfies typeof agent,
    })
    await sendText(home, 'What to plant?')
    const answer = '.home-foot .answer-card[role="status"]'
    const card = home.get(answer)
    expect(card.text()).toContain('Peas')
    await sendText(home, 'When?')
    expect(home.get(answer).element).toBe(card.element)
    expect(card.text()).toMatch(/Peas.*When\?.*In March/su)
    finish()
    await flushPromises()
    expect(card.text()).toMatch(/Peas.*When\?.*In March or April/su)
  })

  it('hides the growing answer for the vaults and continues its chat', async () => {
    const asked: Question[] = []
    const archive = chathistorytest.createMemoryArchive(getNow)
    let finish: () => void = () => undefined
    let running: AbortSignal | undefined
    const home = await mountHome({
      agent: {
        ...agent,
        createChatHistory: () => archive,
        ask: async (question, show, signal) => {
          asked.push(question)
          if (asked.length === 1) {
            running = signal
            show({ step: '', text: 'Sow', isRunning: true })
            await new Promise<void>((resolve) => (finish = resolve))
            show({ step: '', text: 'Sow peas', isRunning: true })
            return asValue({ text: 'Sow peas' })
          }
          return asValue({ text: 'In March' })
        },
      } satisfies typeof agent,
    })
    await sendText(home, 'What should I plant?')
    const answer = '.home-foot .answer-card[role="status"]'
    expect(home.get(answer).text()).toContain('Sow')
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
    expect(home.find(answer).exists()).toBe(false)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(home.find(answer).exists()).toBe(false)
    expect(running?.aborted).toBe(false)
    finish()
    await flushPromises()
    expect(home.find(answer).exists()).toBe(false)

    const chatId = asked[0]!.chatId
    const saved = await archive.getMessages({ chatId })
    expect(saved).toMatchObject({
      ok: true,
      value: {
        messages: [{ text: 'What should I plant?' }, { text: 'Sow peas', status: 'completed' }],
      },
    })
    await sendText(home, 'When?')
    expect(asked[1]?.chatId).toBe(chatId)
    expect(asked[1]?.earlier?.map((one) => one.text)).toEqual(['What should I plant?', 'Sow peas'])
  })

  it('sends the new path of the opening note to the agent after a rename in the vault', async () => {
    const asked: Question[] = []
    const stream = createVaultStream()
    const home = await mountHome({
      agent: createListeningAgent(asked),
      message: 'Add a child note',
      watchVault: stream.watch,
    })

    stream.send({ paths: [], renamed: [{ from: 'Home.md', to: 'House.md' }] })
    await flushPromises()
    await tap(home, '.message-field__agent')
    await tap(home, '.message-field__agent')

    expect(asked[0]?.screen).toEqual({ kind: 'plex', notePath: 'House.md' })
  })

  it('sends the note Plex shows to the agent', async () => {
    const asked: Question[] = []
    const home = await mountHome({
      agent: createListeningAgent(asked),
      message: 'Add a child note',
      plexPath: 'Projects/Atlas decisions.md',
    })

    await tap(home, '.message-field__agent')
    await tap(home, '.message-field__agent')

    expect(asked[0]?.screen).toEqual({
      kind: 'plex',
      notePath: 'Projects/Atlas decisions.md',
    })
  })

  it('loads models before sending and shares that load with the first message', async () => {
    const asked: Question[] = []
    const listening = createListeningAgent(asked)
    const models = await listening.listModels()
    let resolveModels: (value: typeof models) => void = () => undefined
    const loading = new Promise<typeof models>((resolve) => (resolveModels = resolve))
    let loadCount = 0
    const home = await mountHome({
      message: 'Water the beans',
      agent: {
        ...listening,
        listModels: () => {
          loadCount++
          return loading
        },
      },
    })
    expect(loadCount).toBe(1)
    await home.get('.message-field__agent').trigger('click')
    await home.get('.message-field__agent').trigger('click')
    await flushPromises()
    expect(loadCount).toBe(1)
    expect(asked).toEqual([])

    resolveModels(models)
    await flushPromises()
    expect(asked[0]?.model?.title).toBe('Heron')
  })

  it('returns to the chat list from Back in the message field', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Chats"]')
    await tap(home, '.chats-view__row')
    expect(isCurrent(home, 'Page')).toBe(true)
    expect(home.findAll('[data-testid="back"]')).toHaveLength(1)

    await tap(home, '.message-field [aria-label="Back"]')
    expect(isCurrent(home, 'Chats')).toBe(true)
  })

  it('closes the message and keeps its words on a tap of the screen behind it', async () => {
    const home = await mountHome({ message: 'Water the beans' })
    expect(home.find('.home-foot__veil').exists()).toBe(false)
    await home.get('.message-field__agent').trigger('click')
    expect(home.find('.message-field--open').exists()).toBe(true)
    await home.get('.home-foot__veil').trigger('click')
    expect(home.find('.message-field--open').exists()).toBe(false)
    expect(home.emitted('update:message')).toBeUndefined()
  })

  it('opens Numen Sync, where the identity is made, for a message sent on a phone with no identity', async () => {
    const phone = createStoryPhone()
    const asked: Question[] = []
    const home = await mountHome(
      {
        message: 'Water the beans',
        identity: { ...phone.identity, getIdentity: () => Promise.resolve(asValue(undefined)) },
        agent: createListeningAgent(asked),
      },
      phone,
    )
    await home.get('.message-field__agent').trigger('click')
    await home.get('.message-field__agent').trigger('click')
    await flushPromises()

    expect(home.find('[data-testid="sync-screen"]').exists()).toBe(true)
    expect(asked).toStrictEqual([])
  })

  it('keeps the message field open on a chat page', async () => {
    const home = await mountHome()
    await tap(home, 'button[aria-label="Chats"]')
    await tap(home, '.chats-view__row')
    expect(home.get('.message-field__box').attributes('inert')).toBeUndefined()
  })

  it('takes no touch while the vault chosen in the sheet opens', async () => {
    const phone = createStoryPhone()
    let finish: () => void = () => undefined
    const vaults = {
      ...phone.vaults,
      openVault: async (id: string) => {
        await new Promise<void>((resolve) => (finish = resolve))
        return phone.vaults.openVault(id)
      },
    }
    const home = await mountHome({
      menu: {
        vaults,
        health: phone.health,
        usage: phone.usage,
        subscription: phone.subscription,
        sync: phone.sync,
      },
    })
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    const family = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
      (button) => button.textContent?.includes('Family'),
    )
    family?.click()
    await flushPromises()

    expect(home.get('.home-screen').attributes('inert')).toBeDefined()
    expect(home.get('.home-foot').attributes('inert')).toBeDefined()
    finish()
    await flushPromises()
    expect(home.emitted('vault-opened')).toEqual([[{ id: 'family', name: 'Family' }]])
    expect(home.get('.home-screen').attributes('inert')).toBeUndefined()
  })
})

describe('what does not work, at the head of the vault list', () => {
  const ENDED = {
    title: 'Subscription ended',
    detail: 'Changes stay on this device. The cloud deletes your synced vaults on 12/04/2027.',
  }

  async function openVaults(trouble: StoryTrouble) {
    const home = await mountHome({}, createStoryPhone(trouble))
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    return home
  }

  const listRows = () => [
    ...document.querySelectorAll<HTMLElement>('[role="dialog"] [data-testid="problem"]'),
  ]
  const readRows = () =>
    listRows().map((row) =>
      [...row.querySelectorAll('span > span')].map((line) => line.textContent),
    )

  it('shows what a plugin says in a row that opens nothing', async () => {
    await openVaults({})

    expect(readRows()).toStrictEqual([[COMPUTE_LIMIT.text]])
    expect(listRows()[0]?.tagName).not.toBe('BUTTON')
  })

  it('shows an ended subscription with its reason, and a tap opens the Subscription page', async () => {
    const home = await openVaults({ health: [], subscription: 'readOnly' })
    expect(readRows()).toStrictEqual([[ENDED.title, ENDED.detail]])

    listRows()[0]?.click()
    await flushPromises()

    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('subscription')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
  })

  it('shows what Numen Sync says of a subscription that is not known, and opens its page', async () => {
    const home = await openVaults({ health: [SUBSCRIPTION_NEEDED] })
    expect(readRows()).toStrictEqual([[SUBSCRIPTION_NEEDED.text]])

    listRows()[0]?.click()
    await flushPromises()

    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('subscription')
  })

  it('shows only the two worst of three problems, without a counter and a close control', async () => {
    await openVaults({ hasNoBackup: true, subscription: 'readOnly' })

    expect(readRows().map(([title]) => title)).toStrictEqual([ENDED.title, COMPUTE_LIMIT.text])
    const sheet = document.querySelector('[role="dialog"]')
    expect(sheet?.textContent).not.toMatch(/more/)
    expect(sheet?.querySelector('[aria-label^="Dismiss"]')).toBeNull()
  })

  it('says that the cloud vaults are not listed when no plugin names a problem of sync', async () => {
    await openVaults({ listing: SYNC_FAILURE.listing })

    expect(readRows()).toStrictEqual([
      ['Sync does not work', 'The cloud vaults could not be listed'],
      [COMPUTE_LIMIT.text],
    ])
  })
})

describe('the row "Back up your identity" at the head of the vault list', () => {
  const TITLE = 'Back up your identity'

  async function mountWithIdentity(phone = createStoryPhone({ health: [], isVaultSynced: true })) {
    const getIdentity = vi.fn<IdentityAnswer<'getIdentity'>>(() => ({
      identity: createWireIdentity({ isBackedUp: false }),
    }))
    const identity = createIdentityApi(createScriptedIdentityRpc({ getIdentity }))
    const home = await mountHome({ identity }, phone)
    return { home, getIdentity }
  }

  async function openVaults(home: Home): Promise<HTMLElement> {
    await tap(home, 'button[aria-label="Notebook, switch vault"]')
    const sheet = document.querySelector<HTMLElement>('[role="dialog"]')
    if (!sheet) throw new Error('the vault list is not open')
    return sheet
  }

  const findRow = (sheet: HTMLElement) =>
    [...sheet.querySelectorAll('button')].find((button) => button.textContent?.includes(TITLE))

  it('is shown for a synced vault and an identity without a backup, and the home screen shows nothing', async () => {
    const { home } = await mountWithIdentity()
    expect(document.body.textContent).not.toContain(TITLE)

    expect(findRow(await openVaults(home))?.textContent).toContain(
      'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
    )
  })

  it('is shown for a subscription without a synced vault', async () => {
    const { home } = await mountWithIdentity(
      createStoryPhone({ health: [], subscription: 'grace' }),
    )

    expect(findRow(await openVaults(home))).toBeDefined()
  })

  it('is not shown without a subscription and a synced vault', async () => {
    const { home } = await mountWithIdentity(createStoryPhone({ health: [] }))

    expect(findRow(await openVaults(home))).toBeUndefined()
  })

  it('opens the Account page and closes the list on a tap', async () => {
    const { home } = await mountWithIdentity()

    findRow(await openVaults(home))?.click()
    await flushPromises()

    expect(home.get('[data-testid="sync-screen"]').attributes('data-page')).toBe('account')
    expect(document.querySelector('[role="dialog"]')).toBeNull()
  })

  it('is gone once the recovery words are checked', async () => {
    const { home, getIdentity } = await mountWithIdentity()
    findRow(await openVaults(home))?.click()
    await flushPromises()
    getIdentity.mockReturnValue({ identity: createWireIdentity() })
    await tap(home, '[data-testid="sync-screen"]')

    expect(findRow(await openVaults(home))).toBeUndefined()
  })

  it('is not shown on a phone without an identity', async () => {
    const identity = createIdentityApi(createScriptedIdentityRpc({ getIdentity: () => ({}) }))
    const home = await mountHome({ identity }, createStoryPhone({ isVaultSynced: true }))

    expect(findRow(await openVaults(home))).toBeUndefined()
  })
})

function createAgentOfTheCore(
  changes: readonly (acp.ToolCall & { readonly writes?: readonly HistoryWrite[] })[],
  undoRun: (request: { vaultId: string; changeSet: string }) => {
    undone?: string[]
    kept?: string[]
  },
) {
  const tasks: acp.TaskRequest[] = []
  const undos: Array<{ vaultId: string; changeSet: string }> = []
  const written: ReturnType<typeof createHistoryChanges> = []
  const frame = (update: MessageInitShape<typeof acp.TaskFrameSchema>['update']) => ({
    frame: {
      case: 'data' as const,
      value: toBinary(acp.TaskFrameSchema, create(acp.TaskFrameSchema, { update })),
    },
  })
  const transport = createCoreTransport({
    connectionCalls: {
      call: async function* (request) {
        const task = fromBinary(acp.TaskRequestSchema, request.payload)
        tasks.push(task)
        for (const change of changes) {
          yield frame({ case: 'toolCall', value: change })
          const writes =
            change.writes ?? change.locations.map(({ path }) => ({ kind: 'write' as const, path }))
          const run = task.toolContext['app/run'] ?? ''
          written.unshift(...createHistoryChanges(run, writes, written.length + 1))
          yield frame({
            case: 'toolCallUpdate',
            value: { toolCallId: change.toolCallId, status: acp.ToolCallStatus.COMPLETED },
          })
        }
        yield frame({ case: 'agentMessageChunk', value: { text: 'Added the seeds' } })
        yield {
          frame: {
            case: 'done' as const,
            value: toBinary(
              acp.TaskDoneSchema,
              create(acp.TaskDoneSchema, { stopReason: acp.StopReason.END_TURN }),
            ),
          },
        }
      },
      listRows: () => ({
        rows: [
          {
            connectionId: 'numen-agent',
            connectionName: 'Numen agent',
            options: {},
            fields: [{ key: 'model', title: 'Model', optionsFrom: 'llm.models' }],
          },
        ],
      }),
      listRowOptions: () => ({ options: [{ value: 'example/heron', title: 'Heron' }] }),
    },
    history: {
      listChanges: () => ({ changes: written }),
      undoChangeSet: (request) => {
        undos.push({ vaultId: request.vaultId, changeSet: request.changeSet })
        return undoRun(request)
      },
    },
  })
  return {
    tasks,
    undos,
    agent: {
      ...createAgentApi(createAgentClients(transport), () => Promise.resolve(undefined)),
      createChatHistory: () => chathistorytest.createMemoryArchive(),
      permission: agent.permission,
    },
  }
}

const writeOf = (toolCallId: string, path: string) =>
  create(acp.ToolCallSchema, {
    toolCallId,
    title: 'note_write',
    kind: acp.ToolKind.EDIT,
    content: [path],
    locations: [{ path }],
  })

async function sendFromTheViews(home: Home): Promise<void> {
  await home.get('.message-field__agent').trigger('click')
  await home.get('.message-field__agent').trigger('click')
  await flushPromises()
}

const findUndo = (home: Home) =>
  home.findAll('[role="status"] button').find((button) => button.text() === 'Undo')

describe('the undo of an agent run on the home screen', () => {
  it('offers Undo on the card of a run that wrote notes, undoes that run, and says which notes it undid and kept', async () => {
    const core = createAgentOfTheCore(
      [
        writeOf('one', 'Projects/Launch checklist.md'),
        writeOf('two', 'Projects/Atlas decisions.md'),
      ],
      () => ({ undone: ['Projects/Launch checklist.md'], kept: ['Projects/Atlas decisions.md'] }),
    )
    const home = await mountHome({ message: 'Add tomato seeds', agent: core.agent })
    await sendFromTheViews(home)

    const undo = findUndo(home)
    expect(undo).toBeDefined()
    await undo?.trigger('click')
    await flushPromises()

    expect(core.undos).toEqual([
      { vaultId: 'notebook', changeSet: core.tasks[0]?.toolContext['app/run'] },
    ])
    expect(core.undos[0]?.changeSet).toBeTruthy()
    expect(home.get('[role="status"]').text()).toContain(
      'Undone: Launch checklist. Changed since, kept: Atlas decisions',
    )
    expect(findUndo(home)).toBeUndefined()
  })

  const CHAT_PAGE = 'section[aria-label="Page"]'

  const findUndoInChat = (home: Home) =>
    home.findAll(`${CHAT_PAGE} button`).find((button) => button.text() === 'Undo')

  const findCardButtons = (home: Home) =>
    home
      .findAll('.home-foot [role="status"] button:not([aria-expanded])')
      .map((button) => button.text())

  it('shows Undo and OK on an answer that changed a note, and no action on one that did not', async () => {
    const changes = [writeOf('one', 'Projects/Launch checklist.md')]
    const core = createAgentOfTheCore(changes, () => ({}))
    const home = await mountHome({ message: 'Add tomato seeds', agent: core.agent })
    await sendFromTheViews(home)
    expect(findCardButtons(home)).toEqual(['Open chat', 'Undo', 'OK'])

    changes.length = 0
    await home.setProps({ message: 'When do peas go out?' })
    await sendFromTheViews(home)
    expect(findCardButtons(home)).toEqual(['Open chat'])
  })

  it('lists in the chat the notes a run changed, the deleted ones first, until the run is undone', async () => {
    const removal = Object.assign(
      create(acp.ToolCallSchema, {
        toolCallId: 'two',
        title: 'Remove Notes',
        kind: acp.ToolKind.EDIT,
      }),
      {
        writes: [
          {
            kind: 'remove' as const,
            path: '.trash/Projects/Atlas draft.md',
            pathBefore: 'Projects/Atlas draft.md',
          },
        ],
      },
    )
    const core = createAgentOfTheCore(
      [writeOf('one', 'Projects/Launch checklist.md'), removal],
      () => ({
        undone: ['Projects/Launch checklist.md', 'Projects/Atlas draft.md'],
      }),
    )
    const home = await mountHome({ message: 'Tidy up', agent: core.agent })
    await sendFromTheViews(home)
    await tap(home, OPEN_CHAT)
    const listItems = () => home.findAll(`${CHAT_PAGE} li`).map((item) => item.text())
    expect(listItems()).toEqual(['Atlas draft', 'Launch checklist', 'Undo'])

    await findUndoInChat(home)?.trigger('click')
    await flushPromises()

    expect(listItems()).toEqual([])
    expect(home.get(CHAT_PAGE).text()).toContain('Undone: Launch checklist, Atlas draft')
  })

  it('opens the note of a link in the card', async () => {
    const linking: typeof agent = {
      ...agent,
      ask: () => Promise.resolve(asValue({ text: 'See [[Atlas decisions]]' })),
    }
    const home = await mountHome({ message: 'Why?', agent: linking })
    await sendFromTheViews(home)

    await tap(home, '.home-foot [role="status"] a')

    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(
      'Projects/Atlas decisions.md',
    )
  })

  it('names Numen over the text that arrives while no step runs', async () => {
    const writing: typeof agent = {
      ...agent,
      ask: (_question, show) => {
        show({ step: '', text: 'Peas go', isRunning: true })
        return new Promise(() => undefined)
      },
    }
    const home = await mountHome({ message: 'When do peas go out?', agent: writing })
    await sendFromTheViews(home)

    const card = home.get('.home-foot [role="status"]').text()
    expect(card).toContain('Numen')
    expect(card).not.toContain('Waiting for an answer…')
  })
})

const SHAKSHUKA = 'Recipes/Shakshuka.md'
const WEEKLY = 'Meetings/Atlas weekly 12 Jan.m4a'
const ATLAS = 'Projects/Atlas.md'
const OPEN_CHAT = '.home-foot [role="status"] .answer-card__open'

async function openFromList(home: Home, path: string): Promise<void> {
  await tap(home, 'button[aria-label="Notes"]')
  await tap(home, `[data-testid="note-list"] [data-testid="file-row"][data-path="${path}"]`)
}

async function sendText(home: Home, text: string): Promise<void> {
  const isOpen = home.find('.message-field--open').exists()
  if (!isOpen) await tap(home, '.message-field__agent')
  await home.get('.message-field__input').setValue(text)
  await tap(home, '.message-field__agent')
}

async function openChatOfAnswer(home: Home): Promise<void> {
  await sendText(home, 'What is this about?')
  await tap(home, OPEN_CHAT)
}

describe('the buttons of a note under a chat opened from it', () => {
  const isInReach = (home: Home, id: string) =>
    home.findAll(`[data-testid="${id}"]`).map((one) => one.element.closest('[inert]') === null)

  it('leave for the chat and return after it', async () => {
    const home = await mountHome()
    await openFromList(home, SHAKSHUKA)
    expect(isInReach(home, 'edit')).toEqual([true])

    await openChatOfAnswer(home)
    expect(isInReach(home, 'edit')).toEqual([])
    await tap(home, '.message-field [data-testid="back"]')

    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(SHAKSHUKA)
    expect(isInReach(home, 'back')).toEqual([true])
    expect(isInReach(home, 'edit')).toEqual([true])
  })
})

describe('the screen sent to the agent with a message', () => {
  const SCREENS = [
    {
      name: 'note',
      open: (home: Home) => openFromList(home, SHAKSHUKA),
      screen: { kind: 'note', notePath: SHAKSHUKA },
      renamed: { kind: 'note', notePath: 'Recipes/Baked eggs.md' },
      move: { from: SHAKSHUKA, to: 'Recipes/Baked eggs.md' },
    },
    {
      name: 'recording',
      open: (home: Home) => openFromList(home, WEEKLY),
      screen: { kind: 'recording', filePath: WEEKLY },
      renamed: { kind: 'recording', filePath: 'Meetings/Weekly.m4a' },
      move: { from: WEEKLY, to: 'Meetings/Weekly.m4a' },
    },
  ]
  const PLEX = {
    name: 'Plex',
    open: () => Promise.resolve(),
    screen: { kind: 'plex', notePath: ATLAS },
    renamed: { kind: 'plex', notePath: 'Projects/Map.md' },
    move: { from: ATLAS, to: 'Projects/Map.md' },
  }

  async function mountWithStream() {
    const asked: Question[] = []
    const stream = createVaultStream()
    const home = await mountHome({
      agent: createListeningAgent(asked),
      plexPath: ATLAS,
      watchVault: stream.watch,
    })
    return { home, asked, stream }
  }

  it.each(SCREENS)('is the open $name', async ({ open, screen }) => {
    const { home, asked } = await mountWithStream()
    await open(home)

    await sendText(home, 'Add a list of tools here')

    expect(asked[0]?.screen).toEqual(screen)
  })

  it('is the note opened over Plex, and Plex again once the note is closed', async () => {
    const { home, asked } = await mountWithStream()
    await home.setProps({ requested: { path: SHAKSHUKA } })
    await flushPromises()
    await sendText(home, 'Add a list of tools here')
    await tap(home, '[data-testid="back"]')
    await sendText(home, 'Add a child note')

    expect(asked.map((question) => question.screen)).toEqual([
      { kind: 'note', notePath: SHAKSHUKA },
      { kind: 'plex', notePath: ATLAS },
    ])
  })

  it('keeps the note of the moment of sending when another note opens before the request starts', async () => {
    const phone = createStoryPhone()
    const asked: Question[] = []
    let readIdentity = phone.identity.getIdentity
    const home = await mountHome(
      {
        agent: createListeningAgent(asked),
        identity: { ...phone.identity, getIdentity: () => readIdentity() },
      },
      phone,
    )
    await openFromList(home, SHAKSHUKA)
    const identity = await phone.identity.getIdentity()
    let finishIdentity: () => void = () => undefined
    readIdentity = () => new Promise((resolve) => (finishIdentity = () => resolve(identity)))

    await sendText(home, 'Add a list of tools here')
    await home.setProps({ requested: { path: ATLAS } })
    await flushPromises()
    finishIdentity()
    await flushPromises()

    expect(asked[0]?.screen).toEqual({ kind: 'note', notePath: SHAKSHUKA })
  })

  it.each([...SCREENS, PLEX])(
    'is the $name the person came from in a chat opened from its answer',
    async ({ open, screen }) => {
      const { home, asked } = await mountWithStream()
      await open(home)
      await openChatOfAnswer(home)

      await sendText(home, 'Make it shorter')
      await sendText(home, 'And add a title')

      expect(asked.slice(1).map((question) => question.screen)).toEqual([
        { ...screen, isPrevious: true },
        { ...screen, isPrevious: true },
      ])
    },
  )

  it('is nothing in the same chat opened later from the list of chats', async () => {
    const { home, asked } = await mountWithStream()
    await openFromList(home, SHAKSHUKA)
    await openChatOfAnswer(home)
    await sendText(home, 'Make it shorter')
    await tap(home, '[data-testid="back"]')
    await tap(home, '[data-testid="back"]')
    await tap(home, 'button[aria-label="Chats"]')
    const rows = home.findAll('.chats-view__row')
    await rows.find((row) => row.text().includes('What is this about?'))?.trigger('click')
    await flushPromises()

    await sendText(home, 'And add a title')

    expect(asked.slice(1).map((question) => question.screen)).toEqual([
      { kind: 'note', notePath: SHAKSHUKA, isPrevious: true },
      undefined,
    ])
    expect(asked[2]?.chatId).toBe(asked[1]?.chatId)
  })

  it('is nothing in a chat opened from an answer shown over the list of notes', async () => {
    const { home, asked } = await mountWithStream()
    await tap(home, 'button[aria-label="Notes"]')
    await openChatOfAnswer(home)

    await sendText(home, 'Make it shorter')

    expect(asked).toHaveLength(2)
    expect(asked.map((question) => question.screen)).toEqual([undefined, undefined])
  })

  it.each(SCREENS)('has the new path of the open $name after a rename', async (one) => {
    const { home, asked, stream } = await mountWithStream()
    await one.open(home)

    stream.send({ paths: [], renamed: [one.move] })
    await flushPromises()
    await sendText(home, 'Add a list of tools here')

    expect(asked[0]?.screen).toEqual(one.renamed)
  })

  it.each([...SCREENS, PLEX])(
    'has the new path of the $name the person came from after a rename',
    async (one) => {
      const { home, asked, stream } = await mountWithStream()
      await one.open(home)
      await openChatOfAnswer(home)

      stream.send({ paths: [], renamed: [one.move] })
      await flushPromises()
      await sendText(home, 'Make it shorter')

      expect(asked[1]?.screen).toEqual({ ...one.renamed, isPrevious: true })
    },
  )
})

describe('the open note the agent works on', () => {
  const EDITED = '# Shakshuka\nBuy six eggs.'
  const ADDED = '- a cast iron pan'

  /** An agent that adds a line to the note as the core holds it; `read` is the text it found at each message. */
  function createWritingAgent(phone: ReturnType<typeof createStoryPhone>) {
    const read: string[] = []
    const writing: typeof agent = {
      ...agent,
      ask: async () => {
        const { body } = await phone.clients.notes.readNote({ path: SHAKSHUKA })
        read.push(body)
        await phone.clients.notes.writeNote({ path: SHAKSHUKA, body: `${body}\n${ADDED}` })
        return asValue({ text: 'Added the pan' })
      },
    }
    return { agent: writing, read }
  }

  const getBody = (phone: ReturnType<typeof createStoryPhone>, path: string) =>
    phone.getEntries().find((entry) => entry.path === path)?.body

  it('saves the edits before the request starts, and shows them with the change of the agent', async () => {
    const phone = createStoryPhone()
    const writing = createWritingAgent(phone)
    const home = await mountHome({ agent: writing.agent }, phone)
    await openFromList(home, SHAKSHUKA)
    await editNote(home, EDITED)

    await sendText(home, 'Add a list of tools here')

    expect(writing.read).toEqual([EDITED])
    expect(getBody(phone, SHAKSHUKA)).toBe(`${EDITED}\n${ADDED}`)
    expect(readMarkdown(home)).toContain('Buy six eggs.')
    expect(readMarkdown(home)).toContain('a cast iron pan')
  })

  it('saves the edits left under a chat before the next request of that chat starts', async () => {
    const phone = createStoryPhone()
    const writing = createWritingAgent(phone)
    const home = await mountHome({ agent: writing.agent }, phone)
    await openFromList(home, SHAKSHUKA)
    await sendText(home, 'Add a list of tools here')
    await editNote(home, EDITED)
    await tap(home, OPEN_CHAT)

    await sendText(home, 'And a title')

    expect(writing.read[1]).toBe(EDITED)
    expect(getBody(phone, SHAKSHUKA)).toBe(`${EDITED}\n${ADDED}`)
  })

  it('keeps the edits and the message and starts no request when the edits cannot be saved', async () => {
    const phone = createStoryPhone()
    const asked: Question[] = []
    const notes = {
      ...phone.notes,
      writeNote: () => Promise.resolve(asFailure('the note changed since it was read')),
    }
    const home = await mountHome({ agent: createListeningAgent(asked), notes }, phone)
    await openFromList(home, SHAKSHUKA)
    await editNote(home, EDITED)

    await sendText(home, 'Add a list of tools here')

    expect(asked).toEqual([])
    expect(readMarkdown(home)).toBe(EDITED)
    expect(document.querySelector('[role="alert"]')?.textContent).toBe(
      'Note not savedThe note changed since it was read',
    )
    expect(home.get<HTMLTextAreaElement>('.message-field__input').element.value).toBe(
      'Add a list of tools here',
    )
  })

  it('is not written by a message when it has no edits', async () => {
    const phone = createStoryPhone()
    const asked: Question[] = []
    const written: string[] = []
    const notes: typeof phone.notes = {
      ...phone.notes,
      writeNote: (path, prose, baseline) => {
        written.push(path)
        return phone.notes.writeNote(path, prose, baseline)
      },
    }
    const home = await mountHome({ agent: createListeningAgent(asked), notes }, phone)
    await openFromList(home, SHAKSHUKA)

    await sendText(home, 'Add a list of tools here')

    expect(asked).toHaveLength(1)
    expect(written).toEqual([])
  })

  it('stays open under its new path after a rename, and keeps the edits not saved yet', async () => {
    const phone = createStoryPhone()
    const home = await mountHome({}, phone)
    await openFromList(home, SHAKSHUKA)
    await editNote(home, EDITED)

    phone.renameNote(SHAKSHUKA, 'Recipes/Baked eggs.md')
    await flushPromises()
    expect(home.get('[data-testid="note-page"]').attributes('data-path')).toBe(
      'Recipes/Baked eggs.md',
    )
    expect(readMarkdown(home)).toBe(EDITED)
    await tap(home, '[data-testid="edit"]')

    expect(getBody(phone, 'Recipes/Baked eggs.md')).toBe(EDITED)
  })
})

describe('the toast of a problem that lasts', () => {
  /** The value of a warning in HealthSeverity of numen.v1. */
  const WARNING = 2
  const readToast = () => document.querySelector('[data-testid="error"]')?.textContent

  it('announces an ended subscription over the home screen', async () => {
    await mountHome({}, createStoryPhone({ health: [SUBSCRIPTION_NEEDED] }))
    await flushPromises()

    expect(readToast()).toContain(SUBSCRIPTION_NEEDED.text)
  })

  it('does not announce a warning', async () => {
    await mountHome({}, createStoryPhone({ health: [{ ...COMPUTE_LIMIT, severity: WARNING }] }))
    await flushPromises()

    expect(readToast()).toBe('')
  })
})
