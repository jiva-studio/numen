/** Three chats with the agent about the garden, and an agent that answers from a few made-up rules with two models. */
import { asValue } from '@numen/result'
import type { Agent, Chat } from '@/features/agent-chat'

type Reply = Extract<Awaited<ReturnType<Agent['ask']>>, { ok: true }>['value']

const TOPICS: NonNullable<Reply['groups']> = [
  {
    name: 'Beds',
    paths: ['Beds/Tomatoes.md', 'Beds/Compost.md', 'Beds/Mulch.md', 'Beds/Beans.md'],
  },
  { name: 'Plans', paths: ['Plans/Seeds 2027.md', 'Plans/Watering schedule.md'] },
  { name: 'Kitchen', paths: ['Kitchen/Tomato sauce.md', 'Recipes.md'] },
]

const PLANTING =
  'Peas, kale and spinach can go out in March. Start the tomato seedlings indoors; they go out in May, after the last frost.'

export const CHATS: readonly Chat[] = [
  {
    id: 'march',
    title: 'What to plant in March',
    when: 'Yesterday',
    turns: [
      { isMine: true, text: 'What should I plant in March?' },
      { isMine: false, text: PLANTING },
    ],
  },
  {
    id: 'topics',
    title: 'Group notes by topic',
    when: '3 days ago',
    turns: [
      { isMine: true, text: 'Group my garden notes by topic' },
      { isMine: false, text: 'Your notes fall into three topics.', groups: TOPICS },
    ],
  },
  {
    id: 'sauce',
    title: 'Tomato sauce variants',
    when: 'Last week',
    turns: [
      { isMine: true, text: 'Which recipes use San Marzano?' },
      { isMine: false, text: 'Only Tomato sauce mentions San Marzano.' },
    ],
  },
]

const MODELS = [
  { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' },
  { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' },
]

/**
 * Does what a request to add or change starts with, groups notes when asked to, and otherwise talks about planting.
 * Each answer first shows the search it runs.
 */
export const agent: Agent = {
  ask: (question, show) => {
    show({ step: 'search Garden', text: '', isRunning: true })
    return Promise.resolve(asValue(answer(question.text)))
  },
  listModels: () => Promise.resolve(asValue(MODELS)),
  undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
}

function answer(text: string): Reply {
  if (/^(add|create|link|move|rename|delete|put)\b/i.test(text)) {
    return /seed|tomato/i.test(text)
      ? { text: '', action: 'Added “Buy tomato seeds” to Seeds 2027', path: 'Plans/Seeds 2027.md' }
      : { text: '', action: 'Done' }
  }
  if (/group|sort|topic/i.test(text))
    return { text: 'Your notes fall into three topics.', groups: TOPICS }
  return { text: PLANTING }
}
