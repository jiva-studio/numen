/** The tour of the phone for the video: a notebook with a trip, two spoken requests, and the agent that does them. */
import { NOTE_ROLE } from '@numen/core-client'
import { asValue } from '@numen/result'
import type { Agent } from '@/features/agent-chat'
import type { MobileClients } from '@/shared/api/clients'
import { createNote, type Entry } from './entries'
import { VAULTS, type StoryVault } from './vaults'

export const REQUESTS = [
  'Add a plan for a rainy day in Lisbon',
  'Add what to order for breakfast',
] as const

/** When each word of a request is heard after the recording starts, in milliseconds, as the voice of the video says it. */
export const WORD_TIMES: readonly (readonly number[])[] = [
  [450, 650, 770, 1170, 1330, 1490, 1810, 1970, 2090],
  [610, 930, 1210, 1330, 1570, 1850],
]

const LISBON = 'Travel/Lisbon in April.md'
const EAT = 'Travel/Where to eat.md'
const PORTUGUESE = 'Ideas/Learn Portuguese.md'
const RAINY = 'Rainy day in Lisbon'

const REPLACED: readonly Entry[] = [
  createNote(
    'Journal/2027 goals.md',
    ['# 2027 goals', '- Hold a conversation in Portuguese, see [[Learn Portuguese]]'],
    {
      tags: ['goals', 'planning'],
      children: ['Projects/Atlas.md', LISBON, PORTUGUESE, 'Projects/Kitchen renovation.md'],
    },
  ),
  createNote(PORTUGUESE, ['# Learn Portuguese', 'Twenty minutes a day until Lisbon.'], {
    tags: ['learning'],
    children: ['Ideas/Calls with Tomás.md', 'Ideas/Songs to learn.md'],
  }),
  createNote('Ideas/Calls with Tomás.md', ['# Calls with Tomás', 'Every Sunday.'], {}),
  createNote('Ideas/Songs to learn.md', ['# Songs to learn', '- A fado or two'], {}),
  createNote(
    LISBON,
    ['# Lisbon in April', 'Five days, 17 to 21 April, with Mark. Staying in Alfama.'],
    { tags: ['travel'], children: [EAT, 'Travel/Day in Sintra.md', 'Travel/Packing list.md'] },
  ),
  createNote(
    EAT,
    [
      '# Where to eat',
      'Small places near the flat in Alfama. Tomás knows most of them.',
      '## Breakfast',
      '- The café on the corner opens at seven',
      '## Dinner',
      '- Grilled sardines by the river',
      '- Fado and a set menu on Friday, book ahead',
      '- Tomás cooks on the first evening',
      '## For the way',
      '- Bread and cheese from the market before the train to Sintra',
    ],
    { tags: ['food'] },
  ),
  createNote('Travel/Day in Sintra.md', ['# Day in Sintra', 'Pena in the morning.'], {
    tags: ['travel'],
  }),
  createNote('Travel/Packing list.md', ['# Packing list', '- Walking shoes'], {}),
]

export const TOUR_VAULTS: readonly StoryVault[] = VAULTS.map((vault) => {
  if (vault.id !== 'notebook') return vault
  const paths = new Set(REPLACED.map((entry) => entry.path))
  return { ...vault, entries: [...vault.entries.filter((it) => !paths.has(it.path)), ...REPLACED] }
})

const RAINY_BODY = [
  `# ${RAINY}`,
  'Three stops under a roof. For [[Lisbon in April]], with Mark.',
  '## Morning',
  '- The aquarium at ten, before the school groups',
  '- Coffee upstairs, with a view of the big tank',
  '## Lunch',
  '- Something warm by the river, out of the wind',
  '- Leave an hour, nobody hurries here',
  '## Afternoon',
  '- The tile museum: start on the top floor, with the long view of the old city',
  '- The bookshop in the old print works',
  '- A film, if it still rains at five',
  '## Evening',
  '- Pick a place from [[Where to eat]]',
  '- Take a taxi up the hill, the steps are slippery when wet',
  '## Take with you',
  '- One umbrella for two is not enough',
  '- Dry socks for the evening',
  '- The tram card, it works on the metro too',
].join('\n')

const BREAKFAST = [
  '- Um galão: a tall, milky coffee',
  '- Pastel de nata, still warm, with cinnamon',
  '- Torrada: thick toast with salted butter',
]

const wait = (time: number) => new Promise((resolve) => setTimeout(resolve, time))

type Show = Parameters<Agent['ask']>[1]

async function streamText(show: Show, step: string, text: string): Promise<void> {
  const words = text.split(/(?<=\s)/u)
  for (let count = 1; count <= words.length; count++) {
    show({ step, text: words.slice(0, count).join(''), isRunning: true })
    await wait(50)
  }
}

/** The agent of the tour: it makes the note, or adds the lines to it one by one, through the core of the phone. */
export function createTourAgent(clients: MobileClients, models: Agent['listModels']): Agent {
  const { notes } = clients

  const addPlan = async (show: Show) => {
    show({ step: 'note read Lisbon in April', text: '', isRunning: true })
    await wait(700)
    show({ step: `note create ${RAINY}`, text: '', isRunning: true })
    await notes.createRelatedNote({ from: LISBON, role: NOTE_ROLE.CHILD, title: RAINY })
    await notes.writeNote({ path: `${RAINY}.md`, body: RAINY_BODY })
    await wait(1300)
    const text = `Added [[${RAINY}]]: the aquarium, a warm lunch, then **tiles and books**. It is under Lisbon in April.`
    await streamText(show, `note create ${RAINY}`, text)
    return asValue({ text, changes: [{ path: `${RAINY}.md` }], run: 'run-rainy' })
  }

  const addBreakfast = async (show: Show) => {
    show({ step: 'note read Where to eat', text: '', isRunning: true })
    await wait(700)
    const { body } = await notes.readNote({ path: EAT })
    for (let count = 1; count <= BREAKFAST.length; count++) {
      show({ step: 'note edit Where to eat', text: '', isRunning: true })
      const lines = body.split('\n')
      lines.splice(4, 0, ...BREAKFAST.slice(0, count))
      await notes.writeNote({ path: EAT, body: lines.join('\n') })
      await wait(650)
    }
    const text = 'Added three things to order under **Breakfast**.'
    await streamText(show, 'note edit Where to eat', text)
    return asValue({ text, changes: [{ path: EAT }], run: 'run-breakfast' })
  }

  return {
    ask: (question, show) => (question.text === REQUESTS[0] ? addPlan(show) : addBreakfast(show)),
    listModels: models,
    readRunReplies: () => Promise.resolve(new Map()),
    undo: () => Promise.resolve(asValue({ undone: [], kept: [] })),
  }
}
