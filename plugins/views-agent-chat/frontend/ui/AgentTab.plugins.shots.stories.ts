/** The pictures of the agent in the window, and of the models of the agents set up. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { ref } from 'vue'
import { Bot } from '@lucide/vue'
import { byWholeText, createAgentConnections } from '../fixtures'
import { createPaneTab, createRecordedState } from '../fixtures/agentTab'
import { createAgentList, useAgentChoice } from '../model/agents'
import { useAgentConversation, type AgentTabState } from '../model/useAgentConversation'
import type { Conversation } from '../thread'
import type { AgentTabDeps, Turn } from '../types'
import { WORDS } from '../words'

const meta = {
  title: 'Screenshots/Desktop/Plugins/Agent Chat',
  parameters: { layout: 'fullscreen' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

const DEMON: readonly Turn[] = [
  { id: 'a', voice: 'prompt', text: "Why doesn't Maxwell's demon break the second law?" },
  {
    id: 'b',
    voice: 'response',
    text:
      'Because the demon has to remember which molecule is which, and the memory is finite. ' +
      "[[Landauer's principle]] puts the price on clearing it: at least kT ln 2 of heat for " +
      'every bit erased, which is exactly what the sorting saved.\n\n' +
      'Your note [[Entropy]] makes the same point under *Where the two meet*, and ' +
      '[[Boltzmann 1877]] counts the arrangements on p. 373.',
  },
]

/** The agent in a pane of the window beside the note it was asked about, its answer linking to the vault. */
export const InTheWindow: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: {
      place: 'tab',
      tab: { title: 'Agent', icon: Bot },
      note: 'before',
      share: 0.45,
      notePath: "Computation/Landauer's principle.md",
    },
    screenshot: [{ name: 'agent' }],
  },
  render: () => ({
    components: { Tab: createPaneTab(createRecordedState(DEMON)) },
    template: '<Tab />',
  }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement)
    await waitFor(() => expect(canvas.getByText(byWholeText(DEMON[0]!.text))).toBeVisible())
  },
}

const AGENT_ROWS = [
  {
    connectionId: 'c-claude',
    connectionName: 'Claude Code',
    options: { model: 'sonnet-5.5' },
    fields: [
      { key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: false },
      { key: 'reasoning', title: 'Reasoning', optionsFrom: 'llm.reasoning', isRequired: false },
    ],
  },
  {
    connectionId: 'c-antigravity',
    connectionName: 'Antigravity',
    options: {},
    fields: [{ key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: false }],
  },
]

const AGENT_OPTIONS: Readonly<Record<string, readonly string[]>> = {
  'c-claude:model': ['Opus 5.5', 'Sonnet 5.5', 'Haiku 5.5'],
  'c-claude:reasoning': ['Low', 'Medium', 'High'],
  'c-antigravity:model': ['Gemini 4 Argon', 'Gemini 3.8 Flash'],
}

const createChoosingState =
  (rows: typeof AGENT_ROWS) =>
  (deps: AgentTabDeps): AgentTabState => {
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows,
        listOptions: (connectionId, field) =>
          (AGENT_OPTIONS[`${connectionId}:${field}`] ?? []).map((title) => ({
            value: title.toLowerCase().replace(/ /g, '-'),
            title,
            group: '',
          })),
      },
    )
    const list = createAgentList(host, WORDS)
    list.reload().catch(() => undefined)
    const choice = useAgentChoice(host, list)
    const conversation: Conversation = {
      turns: ref([...DEMON]),
      isAnswerPending: ref(false),
      ask: async () => undefined,
      getSourcePath: () => null,
      stop: () => undefined,
    }
    return useAgentConversation(conversation, deps, choice)
  }

/** The rows of the agents with Antigravity first, on a model of its own. */
const ANTIGRAVITY_FIRST: typeof AGENT_ROWS = [
  { ...AGENT_ROWS[1]!, options: { model: 'gemini-4-argon' } },
  AGENT_ROWS[0]!,
]

const renderModelPicker = (rows: typeof AGENT_ROWS) => () => ({
  components: { Tab: createPaneTab(createChoosingState(rows)) },
  template: '<Tab />',
})

const openModels =
  (picker: string): NonNullable<Story['play']> =>
  async ({ canvasElement }) => {
    await userEvent.click(await within(canvasElement).findByRole('button', { name: picker }))
    const list = await within(document.body).findByRole('listbox', { name: 'Model' })
    await waitFor(() =>
      expect(within(list).getByRole('option', { name: 'Opus 5.5' })).toBeVisible(),
    )
  }

const AGENT_FRAME = {
  place: 'tab',
  tab: { title: 'Agent', icon: Bot },
  note: 'before',
  share: 0.45,
}

/** The models of the agents set up, opened from the composer of the agent in the window on Claude Code. */
export const ChoosingAModel: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: AGENT_FRAME,
    screenshot: [{ name: 'models', plugin: 'agents-claude' }],
  },
  render: renderModelPicker(AGENT_ROWS),
  play: openModels('Claude Code · Sonnet 5.5'),
}

/** The models of the agents set up, opened from the composer of the agent in the window on Antigravity. */
export const ChoosingAnAntigravityModel: Story = {
  tags: ['screenshot'],
  parameters: {
    frame: AGENT_FRAME,
    screenshot: [{ name: 'models', plugin: 'agents-antigravity' }],
  },
  render: renderModelPicker(ANTIGRAVITY_FIRST),
  play: openModels('Antigravity · Gemini 4 Argon'),
}
