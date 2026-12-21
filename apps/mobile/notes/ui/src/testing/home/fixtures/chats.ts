/** Three chats with the agent about the notebook, and an agent that answers from a few made-up rules with two models. */
import { asValue } from '@numen/result'
import type { Agent, Chat } from '@/features/agent-chat'

type Reply = Extract<Awaited<ReturnType<Agent['ask']>>, { ok: true }>['value']

const TOPICS: NonNullable<Reply['groups']> = [
  {
    name: 'Atlas',
    paths: [
      'Projects/Atlas.md',
      'Projects/Offline sync design.md',
      'Projects/Atlas decisions.md',
      'Meetings/Atlas weekly 12 Jan.md',
    ],
  },
  {
    name: 'Reading',
    paths: ['Reading/The Design of Everyday Things.md', 'Reading/Thinking in Systems.md'],
  },
  { name: 'Lisbon', paths: ['Travel/Lisbon in April.md', 'Ideas/Learn Portuguese.md'] },
]

const SYNC = [
  'You settled it in the Atlas weekly on 12 January: the newest edit of a field wins, and both versions stay in the history. From your notes:',
  '',
  '- [[Atlas decisions]] records why: surveyors do not want to choose between versions',
  '- [[Field interviews]] showed nobody trusted the old sync icon',
  '- [[Offline sync design]] still lists one open question: Anna wants a conflict screen before the beta',
  '',
  'Your journal of 14 January says Anna was right about the offline badge, so that part is agreed.',
].join('\n')

const BETA = [
  'Three things on the [[Launch checklist]] have no owner or date yet:',
  '',
  '- **Load test**: Marco took it in the weekly, but there is no date',
  '- **First-morning guide**: not started',
  '- **Support rota**: not started',
  '',
  'The beta build is due to both teams by 24 February.',
].join('\n')

export const CHATS: readonly Chat[] = [
  {
    id: 'sync',
    title: 'What we decided about sync',
    when: 'Yesterday',
    turns: [
      { isMine: true, text: 'What did we decide about offline sync?' },
      { isMine: false, text: SYNC },
      { isMine: true, text: 'What is still open before the beta?' },
      { isMine: false, text: BETA },
      { isMine: true, text: 'Remind me to write the first-morning guide' },
      {
        isMine: false,
        text: '',
        action: 'Added “Write the first-morning guide, by 17 Feb” to Launch checklist',
        path: 'Projects/Launch checklist.md',
      },
    ],
  },
  {
    id: 'topics',
    title: 'Group notes by topic',
    when: '3 days ago',
    turns: [
      { isMine: true, text: 'Group my notes from this month by topic' },
      { isMine: false, text: 'Your notes fall into three topics.', groups: TOPICS },
    ],
  },
  {
    id: 'dinner',
    title: 'A quick vegetarian dinner',
    when: 'Last week',
    turns: [
      { isMine: true, text: 'Which of my recipes take under half an hour?' },
      { isMine: false, text: 'Red lentil dal and Shakshuka, both in Weeknight dinners.' },
    ],
  },
]

const MODELS = [
  { connectionId: 'numen-agent', value: 'example/heron', title: 'Heron' },
  { connectionId: 'numen-agent', value: 'example/wren', title: 'Wren' },
]

const MOCKUPS = {
  text: 'Added “Review Anna’s badge mockups” to Launch checklist, before the beta build on 24 February. Linked it from Atlas weekly 12 Jan, where she took the action.',
  action: 'Added “Review Anna’s badge mockups” to Launch checklist',
  path: 'Projects/Launch checklist.md',
  run: 'run-mockups',
}

/**
 * Does what a request to add or change starts with, groups notes when asked to, and otherwise talks about the sync of
 * Atlas. Each answer first shows the search it runs.
 */
export const agent: Agent = {
  ask: (question, show) => {
    show({ step: 'search Notebook', text: '', isRunning: true })
    return Promise.resolve(asValue(answer(question.text)))
  },
  listModels: () => Promise.resolve(asValue(MODELS)),
  undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
}

function answer(text: string): Reply {
  if (/^(add|create|link|move|rename|delete|put)\b/i.test(text)) {
    return /mockup|anna/i.test(text) ? MOCKUPS : { text: '', action: 'Done' }
  }
  if (/group|sort|topic/i.test(text))
    return { text: 'Your notes fall into three topics.', groups: TOPICS }
  return { text: SYNC }
}
