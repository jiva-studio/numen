/** The list of chats on the home screen, over an archive of chats held in memory. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, asValue } from '@numen/result'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import type { ChatHistoryApi } from '@/features/agent-chat'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'

const NO_TIMER: Timer = { start: () => 0, stop: () => undefined }
const NO_KEYBOARD = { getInset: () => 0, watch: () => () => undefined }
const QUESTION = 'Plan for the spring garden'

async function createArchive() {
  const archive = chathistorytest.createMemoryArchive()
  await archive.turns.beginTurn({
    chatId: 'garden',
    runId: 'run',
    questionId: 'question',
    answerId: 'answer',
    parentId: '',
    text: QUESTION,
    agent: 'numen',
    model: 'numen',
  })
  return archive
}

async function openChats(history: ChatHistoryApi, timer = NO_TIMER) {
  const phone = createStoryPhone({ hasChatResults: true })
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
      agent: { ...agent, createChatHistory: () => history },
      plugins: NO_PLUGINS,
      device: { timer, keyboard: NO_KEYBOARD, storage: createMemoryStorage() },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  await home.get('button[aria-label="Chats"]').trigger('click')
  await flushPromises()
  return home
}

type Home = Awaited<ReturnType<typeof openChats>>

const getSheet = (): HTMLElement | null => document.querySelector('[role="dialog"]')

async function press(name: string): Promise<void> {
  const button = [...(getSheet()?.querySelectorAll('button') ?? [])].find(
    (one) => one.textContent?.trim() === name,
  )
  if (!button) throw new Error(`no button ${name}`)
  button.click()
  await flushPromises()
}

async function openMenu(home: Home): Promise<void> {
  await home.get('.chats-view__row').trigger('contextmenu')
  await flushPromises()
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the search of the bar over the chats', () => {
  it('lists the messages found in place of the chats and keeps the query when one is opened', async () => {
    const timer: Timer = {
      start: (run) => {
        run()
        return 0
      },
      stop: () => undefined,
    }
    const home = await openChats(await createArchive(), timer)
    await home.get('button[aria-label="Search chats"]').trigger('click')
    await home.get('.bar-input__input').setValue('offline')
    await flushPromises()

    const found = home.findAll('.chats-view .chats-view__result')
    expect(found).toHaveLength(2)
    expect(home.find('.chats-view__row').exists()).toBe(false)

    await found[0]!.trigger('click')
    await flushPromises()
    expect(home.get<HTMLInputElement>('.bar-input__input').element.value).toBe('offline')
  })
})

describe('the menu of a chat', () => {
  it('deletes the chat on the tap on Delete chat, with no other sheet', async () => {
    const archive = await createArchive()
    const home = await openChats(archive)
    await openMenu(home)
    await press('Delete chat')

    expect(archive.chats.size).toBe(0)
    expect(getSheet()).toBeNull()
    expect(home.find('.chats-view__row').exists()).toBe(false)
  })

  it('keeps a chat that could not be deleted and says so in a toast', async () => {
    const archive = await createArchive()
    const home = await openChats({
      ...archive,
      deleteChat: () =>
        Promise.resolve(asFailure({ code: 'unavailable', message: 'The disk is full' })),
    })
    await openMenu(home)
    await press('Delete chat')

    expect(getSheet()).toBeNull()
    expect(home.get('.chats-view__row').text()).toContain(QUESTION)
    expect(document.body.textContent).toContain('Could not delete the chat')
    expect(home.get('.chats-view').text()).not.toContain('The disk is full')
    expect(home.get('.chats-view').text()).not.toContain('Retry')
  })

  it('keeps the name of a chat that could not be renamed and says so in a toast', async () => {
    const archive = await createArchive()
    const home = await openChats({
      ...archive,
      renameChat: () =>
        Promise.resolve(asFailure({ code: 'unavailable', message: 'The disk is full' })),
    })
    await openMenu(home)
    await press('Rename')
    await press('Rename')

    expect(home.get('.chats-view__row').text()).toContain(QUESTION)
    expect(document.body.textContent).toContain('Could not rename the chat')
    expect(home.get('.chats-view').text()).not.toContain('Retry')
  })

  it('saves the new name of a chat on the return key', async () => {
    const archive = await createArchive()
    const renamed: string[][] = []
    const home = await openChats({
      ...archive,
      renameChat: (chatId, title) => {
        renamed.push([chatId, title])
        return archive.renameChat(chatId, title)
      },
    })
    await openMenu(home)
    await press('Rename')
    const field = getSheet()?.querySelector('input')
    if (!field) throw new Error('no field')
    field.value = 'Garden in April'
    field.dispatchEvent(new Event('input'))
    field.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    await flushPromises()

    expect(renamed).toEqual([['garden', 'Garden in April']])
    expect(getSheet()).toBeNull()
  })
})

describe('the list of chats scrolled to its end', () => {
  it('continues the last day on the next page and starts a heading at local midnight', async () => {
    const archive = await createArchive()
    const cursors: (string | undefined)[] = []
    const newer = new Date(2026, 3, 14, 10).toISOString()
    const earlier = new Date(2026, 3, 14, 0, 15).toISOString()
    const previous = new Date(2026, 3, 13, 23, 45).toISOString()
    const home = await openChats({
      ...archive,
      listChats: async (query) => {
        cursors.push(query.cursor)
        const page = await archive.listChats(query)
        if (!page.ok) return page
        const chat = page.value.chats[0]!
        const chats = query.cursor
          ? [
              { ...chat, chatId: 'seeds', title: 'Seeds', lastMessageAt: earlier },
              { ...chat, chatId: 'soil', title: 'Soil', lastMessageAt: previous },
            ]
          : [{ ...chat, lastMessageAt: newer }]
        return asValue({ ...page.value, chats, nextCursor: query.cursor ? '' : 'next' })
      },
    })
    const list = home.get('.chats-view')
    const element = list.element as HTMLElement
    Object.defineProperties(element, {
      clientHeight: { value: 400 },
      scrollHeight: { value: 2000 },
    })
    element.scrollTop = 1550
    await list.trigger('scroll')
    await list.trigger('scroll')
    await flushPromises()

    expect(cursors.filter(Boolean)).toEqual(['next'])
    expect(list.findAll('h2')).toHaveLength(2)
    expect(list.findAll('section').map((day) => day.findAll('.chats-view__row').length)).toEqual([2, 1])
    expect(list.findAll('.chats-view__row').map((row) => row.text())).toEqual([
      QUESTION,
      'Seeds',
      'Soil',
    ])
  })
})

describe('the order of the chats', () => {
  it('requests the most recent messages first and offers no sort menu', async () => {
    const archive = await createArchive()
    const asked: string[][] = []
    const home = await openChats({
      ...archive,
      listChats: (query) => {
        asked.push([query.sort, query.order])
        return archive.listChats(query)
      },
    })
    expect(asked).toEqual([['lastMessageAt', 'desc']])
    expect(home.find('button[aria-label="Chat options"]').exists()).toBe(false)
  })
})
