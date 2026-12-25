/**
 * The way back in the home screen with the settings in it, over a phone kept in memory: each path once with the
 * floating button and once with the back of Android, which the native half sends as an event of the NumenCore plugin.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, type VNode } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import type { Timer } from '@numen/mobile-ui'
import { asValue } from '@numen/result'
import { createChatHistoryApi } from '@/features/agent-chat'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch } from '@/shared/testing/pluginFetch'
import { HomeScreen } from '@/pages/home'
import { SettingsScreen } from '@/pages/settings'
import type { NavigationStack } from '@/shared/model/navigationStack'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { agent, CHATS, createStoryPhone } from '@/testing/home'
import { tap, tapTestId } from '@/testing/settings/appScreen'
import { createSettingsPhone, type PhoneSetup } from '@/testing/settings/phone'
import { createStoryUsage } from '@/testing/usage'

const android = vi.hoisted(() => {
  const listeners = new Set<() => void>()
  return {
    listeners,
    plugin: {
      addListener: async (event: string, listener: () => void) => {
        if (event === 'back') listeners.add(listener)
        return {
          remove: async () => {
            listeners.delete(listener)
          },
        }
      },
      moveToBackground: vi.fn(async () => undefined),
    },
  }
})

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => android.plugin,
}))

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
const BOOK = 'Reading/The Design of Everyday Things.md'
const SYNC_DESIGN = 'Projects/Offline sync design.md'
const DECISIONS = 'Projects/Atlas decisions.md'

const mounted: VueWrapper[] = []

async function startPhone({ setup = {}, home = {} }: { setup?: PhoneSetup; home?: object } = {}) {
  const phone = createStoryPhone()
  const settings = await createSettingsPhone(setup)
  const usage = createStoryUsage(() => ({ percent: 90, resetsAt: '2027-01-13T12:00:00Z' }))
  const props = {
    vault: phone.getVault(),
    notes: phone.notes,
    files: phone.files,
    menu: {
      vaults: phone.vaults,
      health: phone.health,
      usage: usage.api,
      subscription: phone.subscription,
    },
    identity: phone.identity,
    watchVault: phone.watch,
    chats: CHATS,
    agent,
    device: {
      timer: NO_TIMER,
      keyboard: { getInset: () => 0, watch: () => () => undefined },
      storage: createMemoryStorage(),
    },
    ...home,
  }
  const slots = {
    plex: () => h('p', 'the plex'),
    sync: ({ stack }: { stack: NavigationStack<string> }): VNode =>
      h(SettingsScreen, { apis: settings.apis, stack }),
  }
  const app = mount(defineComponent({ setup: () => () => h(HomeScreen, props, slots) }), {
    attachTo: document.body,
  })
  mounted.push(app)
  await flushPromises()
  return { app, phone }
}

const goBackInAndroid = async (): Promise<void> => {
  for (const listener of android.listeners) listener()
  await flushPromises()
}

const WAYS = [
  { way: 'the floating button', goBack: () => tap('Back') },
  { way: 'the back of Android', goBack: goBackInAndroid },
]

function getScreen(app: VueWrapper): string {
  if (app.get('section[aria-label="Page"]').attributes('inert') !== undefined) return 'home'
  const settings = app.find('[data-testid="settings-screen"] h1')
  if (settings.exists()) return settings.text()
  const note = app.find('[data-testid="note-page"]')
  return note.exists() ? (note.attributes('data-path') ?? '') : 'chat'
}

async function click(app: VueWrapper, selector: string): Promise<void> {
  await app.get(selector).trigger('click')
  await flushPromises()
}

async function openNote(app: VueWrapper, path: string): Promise<void> {
  await tap('Notes')
  await click(app, `[data-testid="note-list"] [data-testid="file-row"][data-path="${path}"]`)
}

async function followLink(app: VueWrapper, title: string): Promise<void> {
  const link = app.findAll('[data-testid="note-page"] button').find((one) => one.text() === title)
  if (!link) throw new Error(`no link ${title}`)
  await link.trigger('click')
  await flushPromises()
}

beforeEach(() => {
  android.plugin.moveToBackground.mockClear()
})

afterEach(() => {
  for (const app of mounted.splice(0)) app.unmount()
  document.body.innerHTML = ''
})

describe.each(WAYS)('going back with $way', ({ goBack }) => {
  it('leads from the subscription opened on the home screen to the home screen', async () => {
    const { app } = await startPhone()
    await tap(/, switch vault$/)
    await tapTestId('open-usage')
    expect(getScreen(app)).toBe('Subscription')

    await goBack()

    expect(getScreen(app)).toBe('home')
  })

  it('leads from the subscription opened in the settings to the settings, then home', async () => {
    const { app } = await startPhone()
    await tap(/, switch vault$/)
    await tapTestId('open-settings')
    await tapTestId('settings-subscription')
    expect(getScreen(app)).toBe('Subscription')

    await goBack()
    expect(getScreen(app)).toBe('Settings')
    await goBack()
    expect(getScreen(app)).toBe('home')
  })

  it('leads through the notes a person followed, then home', async () => {
    const { app } = await startPhone()
    await openNote(app, 'Work.md')
    await followLink(app, 'Atlas')
    await followLink(app, 'Offline sync design')
    expect(getScreen(app)).toBe(SYNC_DESIGN)

    await goBack()
    expect(getScreen(app)).toBe('Projects/Atlas.md')
    expect(app.get('[data-testid="note-page"]').text()).toContain(
      'leads design; Marco owns the tile server',
    )
    await goBack()
    expect(getScreen(app)).toBe('Work.md')
    await goBack()
    expect(getScreen(app)).toBe('home')
  })

  it('leads from a note opened in a chat to the chat, then home', async () => {
    const { app } = await startPhone()
    await tap('Chats')
    await click(app, '.chats-view__row')
    expect(getScreen(app)).toBe('chat')
    const link = app
      .findAll('[aria-label="Page"] a')
      .find((one) => one.text() === 'Atlas decisions')
    await link?.trigger('click')
    await flushPromises()
    expect(getScreen(app)).toBe(DECISIONS)

    await goBack()
    expect(getScreen(app)).toBe('chat')
    await goBack()
    expect(getScreen(app)).toBe('home')
  })

  it('opens a saved chat without an identity and follows a second message in the same chat', async () => {
    const chatId = '11111111-1111-4111-8111-111111111111'
    const first = '22222222-2222-4222-8222-222222222222'
    const second = '33333333-3333-4333-8333-333333333333'
    const at = '2026-01-01T12:00:00Z'
    const chat = {
      chatId,
      sourceRevision: 1,
      title: 'Draft',
      createdAt: at,
      lastMessageAt: at,
      lastModifiedAt: at,
    }
    const message = {
      messageId: first,
      runId: first,
      sequence: 1,
      isInterrupted: false,
      parentId: '',
      text: `[Second](numen://chat/${chatId}/${second})`,
      role: 'assistant',
      at,
      status: 'completed',
      agent: 'Numen',
      model: 'local',
      error: '',
    }
    const plugin = createPluginFetch({
      ListChats: { chats: [chat], revision: 1, nextCursor: '' },
      GetMessages: {
        chat,
        revision: 1,
        hasEarlier: false,
        hasLater: false,
        messages: [message, { ...message, messageId: second, text: 'Second answer' }],
      },
    })
    const caller = createPluginCaller('http://127.0.0.1:41234', 'token', plugin.fetch)
    const { identity } = createStoryPhone()
    const { app } = await startPhone({
      home: {
        identity: { ...identity, getIdentity: () => Promise.resolve(asValue(undefined)) },
        agent: {
          ...agent,
          createChatHistory: () =>
            createChatHistoryApi(caller, 'test.chat-history', () => 'garden'),
          searchHistory: async (query: string) =>
            asValue(
              query === 'answer'
                ? [
                    {
                      chatId,
                      messageId: second,
                      title: 'Draft',
                      excerpt: 'Second answer',
                      ranges: [{ start: 7, end: 13 }],
                    },
                  ]
                : [],
            ),
        },
      },
    })
    await tap('Chats')
    expect(app.get('.chats-view__row').text()).toContain('Draft')
    expect(app.get('.chats-view__row').text()).not.toContain('Second answer')
    expect(plugin.getRequests('GetMessages')).toHaveLength(0)
    await click(app, '.chats-view__row')
    await click(app, '.chat-page a')
    expect(app.get('[aria-current="true"][data-message-id]').attributes('data-message-id')).toBe(
      second,
    )
    expect(plugin.getRequests('GetMessages').at(-1)?.body).toMatchObject({
      chatId,
      messageId: second,
    })
    await goBack()
    expect(getScreen(app)).toBe('home')
    await app.get('.chats-view input').setValue('answer')
    await vi.waitFor(() => expect(app.get('.chats-view .list-row strong').text()).toBe('answer'))
    await click(app, '.chats-view .list-row')
    expect(app.get('[aria-current="true"][data-message-id]').attributes('data-message-id')).toBe(
      second,
    )
    expect(app.find('.chat-page__search').exists()).toBe(false)
    await goBack()
    expect(app.get('.chats-view input').element).toHaveProperty('value', 'answer')
  })

  it('leads from the settings a message opened over a note to the note', async () => {
    const { identity } = createStoryPhone()
    const { app } = await startPhone({
      home: {
        message: 'Water the beans',
        identity: { ...identity, getIdentity: () => Promise.resolve(asValue(undefined)) },
      },
    })
    await openNote(app, BOOK)
    await click(app, '.message-field__agent')
    await click(app, '.message-field__agent')
    expect(getScreen(app)).toBe('Settings')

    await goBack()

    expect(getScreen(app)).toBe(BOOK)
  })

  it('leads from the recovery words opened on the first page of the settings to that page', async () => {
    const { app } = await startPhone({ setup: { isBackedUp: false } })
    await tap(/, switch vault$/)
    await tapTestId('open-settings')
    await tap(/^Back up your identity/)
    expect(getScreen(app)).toBe('Recovery words')

    await goBack()

    expect(getScreen(app)).toBe('Settings')
  })

  it('saves the edits of the note it leaves', async () => {
    const { app, phone } = await startPhone()
    await openNote(app, BOOK)
    await followLink(app, 'Offline sync design')
    await click(app, '[data-testid="edit"]')
    await app.get('[data-testid="editor"]').setValue('One edit wins.')

    await goBack()

    expect(getScreen(app)).toBe(BOOK)
    expect(phone.getEntries().find((entry) => entry.path === SYNC_DESIGN)?.body).toBe(
      'One edit wins.',
    )
  })
})

describe('the back of Android', () => {
  it('moves the app to the background on the home screen only', async () => {
    const { app } = await startPhone()
    await openNote(app, BOOK)

    await goBackInAndroid()
    expect(getScreen(app)).toBe('home')
    expect(android.plugin.moveToBackground).not.toHaveBeenCalled()
    await goBackInAndroid()

    expect(android.plugin.moveToBackground).toHaveBeenCalledOnce()
  })

  it('has no listener after the home screen is unmounted', async () => {
    await startPhone()
    expect(android.listeners.size).toBe(1)

    mounted.pop()?.unmount()
    await flushPromises()

    expect(android.listeners.size).toBe(0)
  })
})

describe('a note opened twice in a row', () => {
  it('is on the stack once', async () => {
    const { app } = await startPhone()
    await tap('Notes')
    const row = app.get(`[data-testid="note-list"] [data-testid="file-row"][data-path="${BOOK}"]`)
    await row.trigger('click')
    await flushPromises()
    await row.trigger('click')
    await flushPromises()

    await tap('Back')

    expect(getScreen(app)).toBe('home')
  })
})
