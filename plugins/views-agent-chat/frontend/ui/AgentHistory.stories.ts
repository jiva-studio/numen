import { defineComponent, h, ref, shallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { asValue } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'
import { useAgentConversation, type AgentTabState } from '../model/useAgentConversation'
import { getChatOpening } from '../lib/chatTarget'
import { createAgentTabDeps } from '../model/tabDeps'
import { createHost } from '../fixtures'
import type { Conversation as ChatConversation } from '../thread'
import AgentTab from './AgentTab.vue'

const meta = {
  title: 'Plugins/Agent Chat/History',
  parameters: { layout: 'fullscreen' },
} satisfies Meta
export default meta
type Story = StoryObj<typeof meta>
const id = (index: number) => '00000000-0000-4000-8000-' + String(index).padStart(12, '0')
const summaries = [
  'Источники для статьи',
  'Набросок статьи о волках',
  'Заметки из экспедиции',
  'Вопросы для биолога',
  'План поездки на север',
  'Список литературы',
  'Зимние маршруты стаи',
  'Карта наблюдений',
  'Как оформить ссылки',
  'Полевой дневник',
  'Старый разговор о книгах',
  'Планы на январь',
].map((title, index) => ({
  title,
  chatId: id(index + 1),
  sourceRevision: 1,
  createdAt: '2026-11-25T10:00:00Z',
  lastMessageAt: new Date(Date.UTC(2026, 11, 24 - index, 10, 44)).toISOString(),
  lastModifiedAt: new Date(Date.UTC(2026, 11, 24 - index, 11, 15)).toISOString(),
}))
const texts = [
  'Хочу начать статью с одной сцены. Как показать, что волки действуют сообща?',
  'На рассвете волки выходят к реке. Один останавливается на берегу, остальные ждут. Через минуту вся стая переходит воду вброд.',
  'Давай оставим эту сцену. Что поставить после неё?',
  'Перейди к записям наблюдателя. Что он смог заметить с другого берега?',
]
const messages = texts.map((text, index): chathistory.SavedMessage => ({
  messageId: id(10 + index),
  runId: id(20 + Math.floor(index / 2)),
  parentId: '',
  sequence: 1,
  isInterrupted: false,
  text,
  role: index % 2 ? 'assistant' : 'user',
  status: 'completed',
  error: '',
  agent: 'Numen',
  model: 'local',
}))
const questions = [
  'Какие книги о поведении волков стоит прочитать?',
  texts[2],
  'Что я записал во время экспедиции?',
  'Как различить следы волка и собаки?',
  'Когда лучше ехать на север?',
  'Какие издания добавить в список?',
  'Какие тропы они выбирают зимой?',
  'Где встречались следы?',
  'Как сослаться на главу книги?',
  'Что мы видели на берегу?',
  'С чего начать подборку?',
  'Какие места стоит посетить?',
]
function getMessages(chat: chathistory.ChatSummary) {
  if (chat.chatId === id(2)) return messages
  const index = summaries.findIndex((row) => row.chatId === chat.chatId)
  return [
    {
      ...messages[0]!,
      messageId: id(100 + index),
      runId: id(200 + index),
      text: questions[index]!,
    },
  ]
}
const createScreen = (hasChat: boolean) =>
  defineComponent({
    name: 'HistoryScreen',
    setup() {
      let chats = [...summaries]
      const api = chathistory.createClient(() => 'writing', {
        async call(method, request) {
          if (method === 'ListChats') {
            const sorted =
              'sort' in request && request.sort === 'lastModifiedAt'
                ? [...chats].sort((a, b) => b.lastModifiedAt.localeCompare(a.lastModifiedAt))
                : chats
            return asValue({ chats: sorted, revision: 1, nextCursor: '' })
          }
          if (method === 'DeleteChat' && 'chatId' in request) {
            chats = chats.filter((row) => row.chatId !== request.chatId)
          }
          if (method === 'RenameChat' && 'chatId' in request && 'title' in request) {
            const title = String(request.title)
            chats = chats.map((row) => (row.chatId === request.chatId ? { ...row, title } : row))
          }
          if (method === 'GetMessages' && 'chatId' in request) {
            const chat = chats.find((row) => row.chatId === request.chatId)
            if (!chat) return asValue({})
            return asValue({
              chat,
              messages: getMessages(chat),
              revision: 1,
              hasEarlier: false,
              hasLater: false,
            })
          }
          return asValue({})
        },
        async *stream(_, __, signal) {
          await new Promise((resolve) => signal.addEventListener('abort', resolve))
          return null
        },
      })
      const active = shallowRef<AgentTabState>()
      function createTab(chatId: string, isArchived: boolean) {
        const conversation: ChatConversation = {
          turns: ref([]),
          isAnswerPending: ref(false),
          ask: async () => undefined,
          getSourcePath: () => null,
          stop: () => undefined,
        }
        const state: AgentTabState = useAgentConversation(conversation, {
          ...createAgentTabDeps(createHost().host),
          history: {
            api,
            search: async (text) => {
              const query = text.toLowerCase()
              return asValue(
                chats.flatMap((chat) => {
                  const names = chat.title.toLowerCase().includes(query)
                    ? [{ chatId: chat.chatId, title: chat.title, excerpt: '' }]
                    : []
                  const matches = getMessages(chat)
                    .filter((message) => message.text.toLowerCase().includes(query))
                    .map((message) => ({
                      chatId: chat.chatId,
                      messageId: message.messageId,
                      title: chat.title,
                      excerpt: message.text,
                    }))
                    .reverse()
                  return [...names, ...matches]
                }),
              )
            },
            chatId,
            start: async () => {
              active.value = createTab(crypto.randomUUID(), false)
            },
            close: () => undefined,
            open: async (target) => {
              const result = await api.getMessages({ chatId: target.chatId })
              const history = state.history
              if (!history || !result.ok) return
              const opening = getChatOpening(result.value, target)
              if (!opening) return
              history.chatId.value = target.chatId
              history.session.show(opening)
            },
          },
        })
        if (state.history)
          runInBackground(
            state.history.session.restore({
              question: '',
              model: null,
              chatId,
              isArchived,
            }),
            reportFailure,
          )
        return state
      }
      active.value = createTab(hasChat ? id(2) : id(90), hasChat)
      return () =>
        h('div', { style: { height: '100vh', width: '100%' } }, [
          h(AgentTab, { state: active.value!, key: active.value?.history?.chatId.value ?? '' }),
        ])
    },
  })
async function openHistory(canvasElement: HTMLElement) {
  const canvas = within(canvasElement)
  await expect(await canvas.findByRole('button', { name: 'Search chats' })).toBeVisible()
  await expect(await canvas.findByText('Набросок статьи о волках')).toBeVisible()
  return canvas
}

/** The recent chats on the page of a new conversation. */
export const List: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    await openHistory(canvasElement)
    await expect(canvasElement.querySelectorAll('.agent-history__row').length).toBe(10)
  },
}

/** A search over the chats that finds a word in the title of one and in its messages. */
export const Search: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'Search chats' }))
    await userEvent.type(await canvas.findByPlaceholderText('Search chats'), 'волки')
    await expect((await canvas.findAllByText('волки')).length).toBe(2)
  },
}

/** A saved chat opened with its messages. */
export const Conversation: Story = {
  render: () => createScreen(true),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(canvasElement).toHaveTextContent('На рассвете волки'))
  },
}

/** A search that matches the title of one chat. */
export const TitleSearch: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'Search chats' }))
    await userEvent.type(await canvas.findByPlaceholderText('Search chats'), 'литературы')
    await expect(await canvas.findByText('литературы')).toBeVisible()
    await expect(canvas.getByRole('button', { name: /Список литературы/ })).toBeVisible()
  },
}

/** The menu of a chat in the list. */
export const ChatMenu: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    const row = await canvas.findByRole('button', { name: /Набросок статьи о волках/ })
    await userEvent.pointer({ target: row, keys: '[MouseRight]' })
    await expect(await within(document.body).findByText('Rename')).toBeVisible()
  },
}

/** The menu of the page itself, which has no action of a chat. */
export const BackgroundMenu: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    const page = canvasElement.querySelector<HTMLElement>('.agent-tab')!
    await userEvent.pointer({ target: page, keys: '[MouseRight]' })
    const menu = await within(document.body).findByRole('menu')
    await expect(within(menu).getByText('New chat')).toBeVisible()
    await expect(within(menu).queryByText('Rename')).toBeNull()
    await expect(canvas.getByRole('button', { name: 'New chat' })).toBeVisible()
  },
}
