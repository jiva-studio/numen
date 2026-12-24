import { defineComponent, h, ref } from 'vue'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { asValue } from '@numen/plugin-sdk'
import { chathistory } from '@numen/plugin-sdk/contracts'
import { useAgentConversation, type AgentTabState } from '../model/useAgentConversation'
import { getChatOpening } from '../lib/chatTarget'
import { createAgentTabDeps } from '../model/tabDeps'
import { createHost } from '../fixtures'
import type { Conversation } from '../thread'
import AgentTab from './AgentTab.vue'

const meta = {
  title: 'Agent/History',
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
      const api = chathistory.createClient(() => 'writing', {
        async call(method, request) {
          if (method === 'ListChats')
            return asValue({ chats: summaries, revision: 1, nextCursor: '' })
          if (method === 'GetMessages' && 'chatId' in request) {
            const chat = summaries.find((row) => row.chatId === request.chatId)
            if (!chat) return asValue({})
            return asValue({
              chat,
              messages: getMessages(chat),
              revision: 1,
              hasEarlier: false,
              hasLater: false,
            })
          }
          if (method === 'SearchChats' && 'query' in request && typeof request.query === 'string') {
            const query = request.query.toLowerCase()
            return asValue({
              hits: summaries.flatMap((chat) => {
                const turns = getMessages(chat)
                const titleMatches = chat.title.toLowerCase().includes(query)
                  ? [
                      {
                        chatId: chat.chatId,
                        title: chat.title,
                        excerpt: turns.filter((m) => m.role === 'user').at(-1)?.text ?? '',
                      },
                    ]
                  : []
                const matches = turns
                  .filter((m) => m.text.toLowerCase().includes(query))
                  .map((m) => ({
                    chatId: chat.chatId,
                    messageId: m.messageId,
                    title: chat.title,
                    excerpt: m.text,
                  }))
                  .reverse()
                return [...titleMatches, ...matches]
              }),
            })
          }
          return asValue({})
        },
        async *stream(_, __, signal) {
          await new Promise((resolve) => signal.addEventListener('abort', resolve))
          return null
        },
      })
      const conversation: Conversation = {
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
          chatId: hasChat ? id(2) : id(90),
          start: async () => undefined,
          close: () => undefined,
          open: async (target) => {
            const result = await api.getMessages({ chatId: target.chatId })
            const history = state.history
            if (!history || !result.ok) return
            const opening = getChatOpening(result.value, target)
            if (!opening) return
            history.chatId.value = target.chatId
            history.show(opening)
          },
        },
      })
      void state.history?.restore(
        {
          question: '',
          model: null,
          turns: [],
          chatId: hasChat ? id(2) : id(90),
          isArchived: hasChat,
        },
        'tab',
      )
      return () => h('div', { style: { height: '100vh', width: '100%' } }, [h(AgentTab, { state })])
    },
  })
async function openHistory(canvasElement: HTMLElement) {
  const canvas = within(canvasElement)
  await expect(await canvas.findByRole('button', { name: 'Search chats' })).toBeVisible()
  await expect(await canvas.findByText('Набросок статьи о волках')).toBeVisible()
  return canvas
}
export const List: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    await openHistory(canvasElement)
    await expect(canvasElement.querySelectorAll('.agent-history__row').length).toBe(10)
  },
}
export const Search: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'Search chats' }))
    await userEvent.type(await canvas.findByPlaceholderText('Search chats'), 'волки')
    await expect((await canvas.findAllByText('волки')).length).toBe(2)
  },
}
export const Conversation: Story = {
  render: () => createScreen(true),
  play: async ({ canvasElement }) => {
    await waitFor(() => expect(canvasElement).toHaveTextContent('На рассвете волки'))
  },
}

export const TitleSearch: Story = {
  render: () => createScreen(false),
  play: async ({ canvasElement }) => {
    const canvas = await openHistory(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: 'Search chats' }))
    await userEvent.type(await canvas.findByPlaceholderText('Search chats'), 'литературы')
    await expect(await canvas.findByText('Какие издания добавить в список?')).toBeVisible()
    await expect(canvas.getByRole('button', { name: /Список литературы/ })).toBeVisible()
  },
}
