/** Three chats with the agent about the notebook, and an agent that answers from a few made-up rules with two models. */
import { asValue } from '@numen/result'
import type { Agent, Chat, ChatHistoryApi } from '@/features/agent-chat'
import { createChatsArchive } from './chatsArchive'

type Reply = Extract<Awaited<ReturnType<Agent['ask']>>, { ok: true }>['value']

const CHECKLIST = 'Projects/Launch checklist.md'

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

const PLAN = [
  BETA,
  '',
  '> Anna: the guide waits for the final icon.',
  '',
  '### What to do first',
  '',
  'Give the load test a date this week. The guide depends on the icon, and [[Field interviews]] showed that nobody trusted the old one.',
  '',
  '### Already settled',
  '',
  '1. The newest edit of a field *wins*',
  '2. Both versions stay in the history',
  '3. The offline badge is part of the beta',
  '',
  'The reasons are in [[Atlas decisions]]. The conflict screen is the only open question in [[Offline sync design]]: Anna wants it before the beta, and Marco would add it after.',
].join('\n')

const ADDED_PLAN: Reply = {
  text: PLAN,
  changes: [{ path: CHECKLIST }],
}

const SYNC_DESIGN = 'Projects/Offline sync design.md'

const addRun = (reply: Reply): Reply => ({ ...reply, run: crypto.randomUUID() })

/** The time between two words of an answer that arrives in parts, in milliseconds. */
const WORD_INTERVAL = 60

export const CHATS: readonly Chat[] = [
  {
    id: 'sync',
    title: 'What we decided about sync',
    when: 'Yesterday',
    turns: [
      { isMine: true, text: 'What did we decide about offline sync?' },
      { isMine: false, text: SYNC },
      { isMine: true, text: 'Put the conflict screen on the list of Offline sync design' },
      {
        isMine: false,
        text: 'It is the last item under Open questions, with Anna as its owner.',
        changes: [{ path: SYNC_DESIGN }],
        run: 'run-conflict-screen',
      },
      { isMine: true, text: 'Move the badge work to March in every note about it' },
      {
        isMine: false,
        text: 'The badge is planned for March everywhere now. Launch checklist keeps the old date of the beta.',
        run: 'run-march',
        changes: [
          { path: SYNC_DESIGN },
          { path: CHECKLIST },
          { path: 'Projects/Atlas decisions.md' },
        ],
      },
      { isMine: true, text: 'Tidy up the notes of the project' },
      {
        isMine: false,
        text: 'I merged the drafts into Atlas and linked the rest from it.',
        run: 'run-tidy',
        changes: [
          { path: 'Projects/Atlas.md' },
          { path: 'Projects/Atlas draft.md', isDeleted: true },
          { path: SYNC_DESIGN },
          { path: CHECKLIST },
          { path: 'Projects/Hiring.md' },
          {
            path: 'Projects/Field interviews with the northern team and what they said about the old icon.md',
          },
          { path: 'Meetings/Atlas weekly 12 Jan.md' },
        ],
      },
      { isMine: true, text: 'What is still open before the beta?' },
      { isMine: false, text: BETA },
      { isMine: true, text: 'Remind me to write the first-morning guide' },
      {
        isMine: false,
        text: '',
        changes: [{ path: CHECKLIST }],
        run: 'run-guide',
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
  changes: [{ path: CHECKLIST }],
}

/**
 * Does what a request to add or change starts with, groups notes when asked to, and otherwise talks about the sync of
 * Atlas. Each answer first shows the search it runs.
 */
export const agent: Agent & { readonly createChatHistory: () => ChatHistoryApi } = {
  createChatHistory: () => createChatsArchive(CHATS),
  ask: (question, show) => {
    show({ step: 'search Notebook', text: '', isRunning: true })
    if (/still open/i.test(question.text)) return streamPlan(show, { text: PLAN })
    if (/^add a plan/i.test(question.text)) return streamPlan(show, addRun(ADDED_PLAN))
    return Promise.resolve(asValue(answer(question.text)))
  },
  listModels: () => Promise.resolve(asValue(MODELS)),
  readRunReplies: (_vaultId, runs) => Promise.resolve(getRunReplies(runs)),
  undo: (_vaultId, run) => Promise.resolve(asValue({ undone: getRunPaths(run), kept: [] })),
}

function getRunPaths(run: string): readonly string[] {
  const reply = CHATS.flatMap((chat) => chat.turns).find((turn) => turn.run === run)
  return reply?.changes?.map((change) => change.path) ?? [CHECKLIST]
}

function getRunReplies(runs: readonly string[]) {
  const replies = CHATS.flatMap((chat) => chat.turns).flatMap(({ run, changes }) =>
    run && changes && runs.includes(run) ? [[run, { run, changes }] as const] : [],
  )
  return new Map(replies)
}

async function streamPlan(
  show: Parameters<Agent['ask']>[1],
  reply: Reply,
): ReturnType<Agent['ask']> {
  const words = PLAN.split(/(?<=\s)/u)
  for (let count = 1; count < words.length; count++) {
    show({
      step: 'note read Launch checklist',
      text: words.slice(0, count).join(''),
      isRunning: true,
    })
    await new Promise((resolve) => setTimeout(resolve, WORD_INTERVAL))
  }
  return asValue(reply)
}

function answer(text: string): Reply {
  if (/^(add|create|link|move|rename|delete|put)\b/i.test(text)) {
    return /mockup|anna/i.test(text) ? addRun(MOCKUPS) : { text: 'Done' }
  }
  if (/group|sort|topic/i.test(text))
    return { text: 'Your notes fall into three topics.', groups: TOPICS }
  return { text: SYNC }
}
