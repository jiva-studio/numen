/**
 * The whole window at rest over fixed example data: the files, the notes, a scanned book and the agent.
 *
 * The book is a picture of its page: the reader that draws a document is the PDF plugin's. The agent's
 * pane is empty for the same reason: views-agent-chat draws the agent chat. The notes are plain text:
 * the notes plugin draws the note editor.
 */
import type { StoryObj } from '@storybook/vue3-vite'
import {
  Book,
  BookOpen,
  Bot,
  FilePlus,
  FileText,
  Folder,
  FolderOpen,
  FolderTree,
  Waypoints,
} from '@lucide/vue'
import { ref } from 'vue'
import { Tree, getKeyChord } from '@numen/ui'
import type { Keystroke, Row, TextRange } from '@numen/ui'
import { WorkspaceLayout, type Tab, type Workspace as State } from '@/features/workspace'
import { Palette } from '@/features/palette'
import type { PaletteGroup, PaletteItem } from '@/features/palette'

export const NOTE = 'note'
export const BOOK = 'book'
export const AGENT = 'agent'
export const FILES = 'files'
export const OTHER_NOTE = 'demon'

const TABS: readonly Tab[] = [
  { id: NOTE, title: 'Entropy' },
  { id: BOOK, title: 'Boltzmann 1877' },
  { id: OTHER_NOTE, title: "Maxwell's demon" },
  { id: AGENT, title: 'Agent' },
  { id: FILES, title: 'Files' },
]

/** What each tab is drawn as before its name, as the application draws it. */
const TAB_ICONS: Readonly<Record<string, typeof FileText>> = {
  [NOTE]: FileText,
  [OTHER_NOTE]: FileText,
  [BOOK]: BookOpen,
  [AGENT]: Bot,
  [FILES]: FolderTree,
}

const getTabIcon = (id: string) => TAB_ICONS[id]

/** The folders of the vault the window is drawn over. */
const ROWS: readonly Row[] = [
  {
    id: 'physics',
    name: 'Physics',
    hasChildren: true,
    rows: [
      { id: 'entropy', name: 'Entropy.md', hasChildren: false },
      { id: 'mixing', name: 'Entropy of mixing.md', hasChildren: false },
      { id: 'second-law', name: 'The second law.md', hasChildren: false },
      { id: 'free-energy', name: 'Free energy.md', hasChildren: false },
    ],
  },
  {
    id: 'computation',
    name: 'Computation',
    hasChildren: true,
    rows: [
      { id: 'shannon-entropy', name: 'Shannon entropy.md', hasChildren: false },
      { id: 'landauer', name: "Landauer's principle.md", hasChildren: false },
    ],
  },
  {
    id: 'reading',
    name: 'Reading',
    hasChildren: true,
    rows: [
      { id: 'boltzmann-pdf', name: 'Boltzmann 1877.pdf', hasChildren: false },
      { id: 'shannon-pdf', name: 'Shannon 1948.pdf', hasChildren: false },
    ],
  },
  { id: 'inbox', name: 'Inbox.md', hasChildren: false },
  { id: 'reading-list', name: 'Reading list.md', hasChildren: false },
]

const OPEN = ['physics', 'computation', 'reading']

const getIcon = (id: string, open: boolean) => {
  const row =
    ROWS.find((one) => one.id === id) ??
    ROWS.flatMap((one) => one.rows ?? []).find((one) => one.id === id)
  if (row?.hasChildren) return open ? FolderOpen : Folder
  if (row?.name.endsWith('.pdf')) return Book
  return FileText
}

/**
 * A note is the prose below its frontmatter, which is what a tab holds. The
 * title is the frontmatter's, so the body does not open by saying it again.
 */
const MARKDOWN = `How many arrangements a state could have been made of, counted the same way in a gas and in a message. Boltzmann counted the microstates a temperature leaves open; Shannon counted the messages a channel could have sent, and the two counts came out as one expression.

## Where the two meet

A demon that sorts fast molecules from slow ones appears to lower the entropy of the gas for nothing. It does not: sorting means knowing which molecule is which, and the knowing is paid for when the memory holding it is cleared.

- Boltzmann, 1877 — *Über die Beziehung*, p. 373
- Shannon, 1948 — the same logarithm, in bits
- Landauer, 1961 — what clearing one bit costs

> The measure is not about heat. It is about how much a description leaves open.

## What is still open

Whether [[Free energy]] belongs under this note or beside it. The counting there assumes a temperature the surroundings hold fixed, and that assumption is nowhere above.
`

/** A second note, for a pane opened beside the first one. */
const OTHER = `A thought experiment of 1867: a being small enough to see single molecules stands at a door between two halves of a box, and lets the fast ones through one way and the slow ones the other.

## Why it looks free

Nothing is pushed and nothing is heated. The gas ends sorted, hot on one side and cold on the other, and no work appears to have been done to sort it.

## Where the bill arrives

The being has to know which molecule is which, and it has to hold that knowledge somewhere. The memory fills, and clearing it costs what [[Landauer's principle]] says a bit costs.

> The demon does not break the second law. It pays for the sorting in a currency nobody was counting.
`

/**
 * The document a search opens, as lines on each of its pages. It is defined here
 * and not fetched, so the book rendering uses real book text. It is broken into
 * lines in the source because the page renderer cannot break lines.
 */
const BOOK_PAGES: readonly (readonly string[])[] = [
  [
    '§ 6.  THE COUNT OF ARRANGEMENTS',
    '',
    'Let a quantity of gas be enclosed, and let the total energy',
    'it holds be fixed. The molecules may then be arranged in a',
    'great many ways without that total being disturbed, and no',
    'measurement made upon the gas as a whole distinguishes one',
    'such arrangement from another.',
    '',
    'The number of these arrangements is not a property of any',
    'one of them. It belongs to the description: it says how much',
    'that description has left open. Where the description is',
    'exact, the number is one, and its logarithm vanishes.',
    '',
    'It is this logarithm, and not the heat, that the second law',
    'is a statement about. A quantity of gas passes from an',
    'arrangement that could have been reached in few ways to one',
    'that could have been reached in many, because there are more',
    'of the latter to be reached.',
  ],
  [
    'The same counting serves wherever a description leaves some-',
    'thing open. A channel that may carry any of a great number of',
    'messages is described by the logarithm of that number, and',
    'the description is improved exactly as the number falls.',
    '',
    'Nothing in the argument is peculiar to molecules. What is',
    'counted are the possibilities a statement admits, and the',
    'measure of them is the same whether the statement is made',
    'about a gas, about a message, or about the contents of a',
    'memory that is about to be cleared.',
    '',
    'The objection has been raised that a sufficiently attentive',
    'observer, able to see each molecule and to open a door for',
    'the swift ones alone, would lower the count without expend-',
    'ing work, and so defeat the law.',
  ],
  [
    'The objection does not hold. To open the door for the swift',
    'ones the observer must know which are swift, and the knowing',
    'occupies a memory. That memory is finite; to go on sorting,',
    'the observer must clear it.',
    '',
    'The clearing is the payment. It is exacted not at the door',
    'but at the moment the record of a molecule is destroyed, and',
    'it is exacted at the same rate at which the sorting reduced',
    'the count. The books balance, and the law stands.',
    '',
    'What the law forbids, then, is not a clever machine but a',
    'description that improves itself for nothing.',
  ],
]

/** Where in the volume those pages stand, which is the number printed on them. */
const BOOK_FIRST = 372

/** How a page of that document is drawn: letter paper, one line at a time. */
const PAPER = { wide: 612, high: 792 }
const MARGIN = 84
const FIRST = 132
const LEADING = 27

const escapeHtml = (line: string) =>
  line.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

const renderPage = (page: number): string => {
  const leaf = page - BOOK_FIRST
  const lines = BOOK_PAGES[leaf] ?? []
  const activeSet = lines
    .map((line, index) => {
      const y = FIRST + index * LEADING
      const weight = index === 0 && leaf === 0 ? ' font-weight="600" letter-spacing="1.2"' : ''
      return `<text x="${MARGIN}" y="${y}" font-family="Georgia, serif" font-size="16"${weight} fill="#1b1b1b">${escapeHtml(line)}</text>`
    })
    .join('')
  const number = `<text x="${PAPER.wide / 2}" y="${PAPER.high - 54}" text-anchor="middle" font-family="Georgia, serif" font-size="13" fill="#5a5a5a">${page + 1}</text>`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${PAPER.wide}" height="${PAPER.high}"><rect width="100%" height="100%" fill="#fbfaf7"/>${activeSet}${number}</svg>`
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}

const findWord = (title: string, word: string): TextRange[] => {
  const spans: TextRange[] = []
  const lower = title.toLowerCase()
  for (let pos = lower.indexOf(word); pos >= 0; pos = lower.indexOf(word, pos + 1)) {
    spans.push({ start: pos, end: pos + word.length })
  }
  return spans
}

const TRAVEL = { id: 'travel', text: 'Show in plex' }
const READ = { id: 'read', text: 'Open note' }
const READ_AT = { id: 'readAt', text: 'Open at this heading' }
const READ_DOCUMENT = { id: 'readDocument', text: 'Open the document here' }

const createItem = (id: string, title: string): PaletteItem => ({
  id,
  title,
  at: findWord(title, 'entrop'),
  actions: [TRAVEL, READ],
})

const createHeadingItem = (id: string, title: string, note: string): PaletteItem => ({
  id,
  title,
  at: findWord(title, 'entrop'),
  detail: note,
  actions: [READ_AT, TRAVEL],
})

const createPassageItem = (
  id: string,
  source: string,
  text: string,
  actions: NonNullable<PaletteItem['actions']>,
): PaletteItem => ({
  id,
  title: source,
  detail: text,
  detailAt: findWord(text, 'entrop'),
  actions,
})

/**
 * What one search turns up, in the three groups the window draws: the names it
 * matched, the text it was found in, and what means the same without saying it.
 */
const GROUPS: readonly PaletteGroup[] = [
  {
    id: 'names',
    title: 'Names',
    items: [
      createItem('n1', 'Entropy'),
      createItem('n2', 'Entropy of mixing'),
      createHeadingItem('n3', 'Entropy as missing information', 'Shannon entropy'),
    ],
  },
  {
    id: 'text',
    title: 'Text',
    items: [
      createPassageItem(
        't1',
        'Boltzmann 1877',
        'the entropy of a state is the logarithm of the number of arrangements it ' +
          'could have been made of',
        [READ_DOCUMENT],
      ),
      createPassageItem(
        't2',
        'The second law',
        'entropy never falls in a closed system, which is the whole of it stated ' + 'in one line',
        [READ, TRAVEL],
      ),
    ],
  },
  {
    id: 'meaning',
    title: 'Meaning',
    items: [
      createPassageItem(
        'm1',
        "Landauer's principle",
        'clearing one bit of memory costs at least kT ln 2 of heat, which is what ' +
          'the sorting has to pay for',
        [READ, TRAVEL],
      ),
      createPassageItem(
        'm2',
        "Maxwell's demon",
        'a demon that sorts fast molecules from slow ones appears to lower the ' +
          'disorder of a gas for nothing',
        [READ, TRAVEL],
      ),
    ],
  },
]

/** A keyboard to draw the chords for. */
const KEYBOARD = 'Macintosh'

const RUN = [{ id: 'run', text: 'Run it' }]

const createCommand = (id: string, title: string, keys?: Keystroke): PaletteItem => ({
  id,
  title,
  actions: RUN,
  ...(keys ? { keys } : {}),
})

/** The commands over the window itself, offered whatever is in front. */
const OVER_WINDOW: PaletteGroup = {
  id: 'window',
  title: 'General',
  items: [
    createCommand('note', 'New note', getKeyChord('n', KEYBOARD)),
    createCommand('plex', 'New plex'),
    createCommand('agent', 'New agent', getKeyChord('a', KEYBOARD, true)),
    createCommand('appearance', 'Change theme'),
  ],
}

/** The commands over the vault, offered whatever is in front. */
const OVER_VAULT: PaletteGroup = {
  id: 'vault',
  title: 'Vault',
  items: [
    createCommand('goto', 'Go to a note', getKeyChord('g', KEYBOARD)),
    createCommand('openVault', 'Open vault'),
  ],
}

/** What the commands offer over a note, in the three groups the window draws them in. */
const COMMANDS: readonly PaletteGroup[] = [
  {
    id: 'note',
    title: 'Note',
    items: [
      createCommand('read', 'Open note'),
      createCommand('beside', 'Open beside'),
      createCommand('travel', 'Show in plex', getKeyChord('p', KEYBOARD, true)),
      createCommand('child', 'New child note', getKeyChord('c', KEYBOARD, true)),
      createCommand('parent', 'New parent note'),
      createCommand('ask', 'Ask the agent'),
    ],
  },
  OVER_WINDOW,
  OVER_VAULT,
]

/**
 * What the commands offer over a scanned book: the texts the plugins make of
 * the file, each by the plugin that makes it, above the window and the vault.
 */
export const FILE_COMMANDS: readonly PaletteGroup[] = [
  {
    id: 'file',
    title: 'File',
    items: [
      createCommand('recognise', 'Recognise the text with Document OCR'),
      createCommand('proofread', 'Proofread the text with LLM Proofreading'),
    ],
  },
  OVER_WINDOW,
  OVER_VAULT,
]

interface Screen {
  readonly workspace: () => State
  readonly panel?: 'search' | 'commands' | null
  readonly commands?: readonly PaletteGroup[]
  readonly selected?: readonly string[]
  readonly hasBars?: boolean
}

/** The bars of the window drawn as stand-ins, with the lengths the bar plugins give them. */
const BARS = {
  root: 'height: 100vh; display: grid; grid-template-rows: auto minmax(0, 1fr)',
  title:
    'display: grid; grid-template-columns: auto auto 1fr 7rem; align-items: center; ' +
    'block-size: calc(2 * var(--numen-chrome-unit)); background: var(--numen-titlebar); ' +
    'border-block-end: 1px solid var(--numen-rule); color: var(--numen-ink); ' +
    'font-size: var(--numen-chrome-text-2)',
  circles:
    'display: flex; gap: calc(0.5 * var(--numen-chrome-unit)); ' +
    'padding-inline: calc(0.75 * var(--numen-chrome-unit))',
  circle: 'inline-size: 12px; block-size: 12px; border-radius: 50%',
  commands:
    'display: flex; gap: var(--numen-chrome-unit); padding-inline: calc(0.5 * var(--numen-chrome-unit))',
  colors: ['var(--numen-alarm)', 'var(--numen-caution-fg)', 'var(--numen-positive)'],
}

/** The window with the panes of `workspace`, and the palette over them when `panel` names one. */
export const drawWindow = ({
  workspace,
  panel = null,
  commands = COMMANDS,
  selected = [],
  hasBars = false,
}: Screen): ReturnType<NonNullable<StoryObj['render']>> => ({
  components: { WorkspaceLayout, Palette, Tree, FolderTree, Waypoints, FilePlus },
  setup() {
    const target = ref<State>(workspace())
    const text = ref(MARKDOWN)
    const other = ref(OTHER)
    const searchQuery = ref(panel === 'search' ? 'entrop' : '')
    return {
      layout: target,
      text,
      other,
      typed: searchQuery,
      panel,
      selected,
      groups: panel === 'commands' ? commands : GROUPS,
      placeholder: panel === 'commands' ? 'Type a command' : 'Search',
      book: renderPage(BOOK_FIRST),
      TABS,
      ROWS,
      OPEN,
      getIcon,
      getTabIcon,
      NOTE,
      BOOK,
      OTHER_NOTE,
      AGENT,
      FILES,
      hasBars,
      BARS,
    }
  },
  template: `
    <div :style="hasBars ? BARS.root : 'height: 100vh'">
      <header v-if="hasBars" :style="BARS.title">
        <span :style="BARS.circles"><i v-for="color in BARS.colors" :key="color" :style="[BARS.circle, { background: color }]" /></span>
        <span :style="BARS.commands"><FolderTree :size="15" /><Waypoints :size="15" /><FilePlus :size="15" /></span>
        <span style="text-align: center">numen — Physics</span>
        <span />
      </header>
      <WorkspaceLayout v-model="layout" :tabs="TABS" handle-label="Resize panes">
        <!-- Lucide draws on a 24 grid, and the stroke is given in those units. -->
        <template #icon="{ id }">
          <component
            :is="getTabIcon(id)"
            v-if="getTabIcon(id)"
            style="inline-size: 100%; block-size: 100%; stroke-width: 1.75; opacity: 0.75"
          />
        </template>

        <template #tab="{ id }">
          <textarea v-if="id === NOTE" v-model="text" aria-label="Note" class="h-full w-full resize-none bg-transparent p-6 font-sans text-base text-ink" />
          <textarea v-else-if="id === OTHER_NOTE" v-model="other" aria-label="Other note" class="h-full w-full resize-none bg-transparent p-6 font-sans text-base text-ink" />
          <section v-else-if="id === AGENT" class="h-full" aria-label="Agent" />
          <div
            v-else-if="id === BOOK"
            role="region"
            aria-label="Pages"
            style="block-size: 100%; overflow: auto; display: flex; justify-content: center; padding: 24px"
          >
            <img :src="book" alt="Page 373 of Boltzmann 1877" style="inline-size: 100%; max-inline-size: 612px; block-size: auto; align-self: flex-start" />
          </div>
          <Tree
            v-else-if="id === FILES"
            :rows="ROWS"
            :open="OPEN"
            :selected="selected"
            name="Vault files"
          >
            <template #icon="{ id, open }">
              <component :is="getIcon(id, open)" class="size-4 shrink-0 text-hushed" />
            </template>
          </Tree>
        </template>
      </WorkspaceLayout>
      <Palette
        v-if="panel"
        v-model="typed"
        :groups="groups"
        is-open
        :words="{ placeholder }"
      />

    </div>
  `,
})
