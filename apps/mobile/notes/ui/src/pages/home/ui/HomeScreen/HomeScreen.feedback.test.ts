/** Copy and the ratings under the replies of a chat, and the sheet that sends one. */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { asFailure, asValue } from '@numen/result'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { NO_PLUGINS, agent, createStoryPhone } from '@/testing/home'
import HomeScreen from './HomeScreen.vue'
import type { HomeScreenProps } from './HomeScreen.types'

const NO_KEYBOARD = { getInset: () => 0, watch: () => () => undefined }

async function createArchive(status: 'completed' | 'failed' = 'completed', text = 'Sow them in March.') {
  const archive = chathistorytest.createMemoryArchive()
  await archive.turns.beginTurn({
    chatId: 'garden',
    runId: 'run',
    questionId: 'question',
    answerId: 'answer',
    parentId: '',
    text: 'When do I sow peas?',
    agent: 'numen-agent',
    model: 'example/wren',
  })
  await archive.turns.finishTurn({
    chatId: 'garden',
    runId: 'run',
    sequence: 1,
    text,
    status,
    ...(status === 'failed' ? { error: 'The model did not answer' } : {}),
  })
  return archive
}

async function openChat(
  archive: Awaited<ReturnType<typeof createArchive>>,
  send: HomeScreenProps['agent']['feedback']['send'] = async () => asValue(undefined),
) {
  const phone = createStoryPhone({ hasChatResults: true })
  const sent: Parameters<HomeScreenProps['agent']['feedback']['send']>[0][] = []
  const copied: string[] = []
  const timers: (() => void)[] = []
  const timer = { start: (run: () => void) => timers.push(run), stop: () => undefined }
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
      agent: {
        ...agent,
        createChatHistory: () => archive,
        copyText: async (text) => {
          copied.push(text)
          return asValue(undefined)
        },
        feedback: {
          device: { platform: 'android', appVersion: '1.4.0' },
          send: (item) => {
            sent.push(item)
            return send(item)
          },
        },
      },
      plugins: NO_PLUGINS,
      device: { timer, keyboard: NO_KEYBOARD, storage: createMemoryStorage() },
    },
    slots: { plex: '<p>the plex</p>' },
  })
  await flushPromises()
  const open = async (): Promise<void> => {
    await home.get('button[aria-label="Chats"]').trigger('click')
    await home.get('.chats-view__row').trigger('click')
    await flushPromises()
  }
  await open()
  return { home, sent, copied, timers, open }
}

type Opened = Awaited<ReturnType<typeof openChat>>

const findIcon = ({ home }: Opened, name: string) => home.find(`.chat-page button[aria-label="${name}"]`)

async function tapIcon(opened: Opened, name: string): Promise<void> {
  await findIcon(opened, name).trigger('click')
  await flushPromises()
}

const getSheet = (): HTMLElement | null => document.querySelector('[role="dialog"]')

const getTitle = (): string =>
  document.getElementById(getSheet()?.getAttribute('aria-labelledby') ?? '')?.textContent?.trim() ?? ''

async function press(name: string): Promise<void> {
  const button = [...(getSheet()?.querySelectorAll('button') ?? [])].find(
    (one) => one.textContent?.trim() === name,
  )
  if (!button) throw new Error(`no button ${name}`)
  button.click()
  await flushPromises()
}

async function writeComment(text: string): Promise<void> {
  const field = getSheet()?.querySelector('textarea')
  if (!field) throw new Error('no comment')
  field.value = text
  field.dispatchEvent(new Event('input'))
  await flushPromises()
}

async function addConversation(): Promise<void> {
  getSheet()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click()
  await flushPromises()
}

afterEach(() => {
  document.body.innerHTML = ''
})

describe('the icons under a reply', () => {
  it('are under a reply with words, and not under the question', async () => {
    const chat = await openChat(await createArchive())

    expect(chat.home.findAll('.chat-page button[aria-label="Copy"]')).toHaveLength(1)
  })

  it('are not under a reply that failed with no words', async () => {
    const chat = await openChat(await createArchive('failed', ''))

    expect(chat.home.get('.chat-page').text()).toContain('The model did not answer')
    expect(findIcon(chat, 'Copy').exists()).toBe(false)
  })

  it('copy the words of the reply, and say so for a moment', async () => {
    const chat = await openChat(await createArchive('failed', 'Sow them'))

    await tapIcon(chat, 'Copy')
    expect(chat.copied).toEqual(['Sow them'])
    expect(findIcon(chat, 'Copied').exists()).toBe(true)

    chat.timers.forEach((run) => run())
    await flushPromises()
    expect(findIcon(chat, 'Copy').exists()).toBe(true)
  })
})

describe('the sheet of a rating', () => {
  it('sends nothing before Send and nothing on Cancel', async () => {
    const chat = await openChat(await createArchive())

    await tapIcon(chat, 'Report')
    expect(getTitle()).toBe('Report')
    await press('Cancel')

    expect(getSheet()).toBeNull()
    expect(chat.sent).toEqual([])
    expect(findIcon(chat, 'Report').attributes('aria-pressed')).toBe('false')
  })

  it('sends the comment with the reply, its question and its model, without the conversation', async () => {
    const chat = await openChat(await createArchive())

    await tapIcon(chat, 'Report')
    await writeComment('It is too early')
    await press('Send')

    expect(chat.sent).toEqual([
      {
        id: expect.any(String) as string,
        topic: 'chat',
        rating: 'down',
        comment: 'It is too early',
        question: 'When do I sow peas?',
        reply: 'Sow them in March.',
        model: 'example/wren',
      },
    ])
    expect(getSheet()).toBeNull()
    expect(findIcon(chat, 'Report').attributes('aria-pressed')).toBe('true')
  })

  it('sends the conversation once the person added it', async () => {
    const chat = await openChat(await createArchive())

    await tapIcon(chat, 'Good reply')
    await addConversation()
    await press('Send')

    expect(chat.sent[0]).toMatchObject({
      rating: 'up',
      conversation: 'User:\nWhen do I sow peas?\n\nAssistant:\nSow them in March.',
    })
  })

  it('stays open with the comment and the reason when the send failed, and sends the same id again', async () => {
    const answers = [asFailure('There is no connection'), asValue(undefined)]
    const chat = await openChat(await createArchive(), async () => answers.shift() ?? asValue(undefined))

    await tapIcon(chat, 'Report')
    await writeComment('It is too early')
    await press('Send')
    expect(getSheet()?.textContent).toContain('There is no connection')
    expect(getSheet()?.querySelector('textarea')?.value).toBe('It is too early')
    expect(findIcon(chat, 'Report').attributes('aria-pressed')).toBe('false')

    await press('Send')
    expect(chat.sent).toHaveLength(2)
    expect(chat.sent[1]?.id).toBe(chat.sent[0]?.id)
    expect(getSheet()).toBeNull()
  })

  it('sends one item for two taps on Send', async () => {
    const chat = await openChat(await createArchive(), () => new Promise(() => undefined))

    await tapIcon(chat, 'Report')
    await press('Send')
    await press('Sending…')

    expect(chat.sent).toHaveLength(1)
  })

  it('leaves no mark once the chat is opened again', async () => {
    const chat = await openChat(await createArchive())
    await tapIcon(chat, 'Good reply')
    await press('Send')
    expect(findIcon(chat, 'Good reply').attributes('aria-pressed')).toBe('true')

    await chat.home.get('button[aria-label="Back"]').trigger('click')
    await flushPromises()
    await chat.open()

    expect(findIcon(chat, 'Good reply').attributes('aria-pressed')).toBe('false')
  })
})
