/** What the stories of the agent tab share: a recorded conversation and the tab the plugin's kind opens on it. */
import { defineComponent, h, ref } from 'vue'
import { createAgentKind } from '../model/kind'
import { useAgentConversation, type AgentTabState } from '../model/useAgentConversation'
import type { Conversation } from '../thread'
import type { AgentTabDeps, Turn } from '../types'
import AgentTab from '../ui/AgentTab.vue'
import { createHost, type HostOptions } from './host'

export const createRecordedState =
  (turn: readonly Turn[]) =>
  (deps: AgentTabDeps): AgentTabState => {
    const conversation: Conversation = {
      turns: ref([...turn]),
      isAnswerPending: ref(false),
      ask: async () => undefined,
      getSourcePath: () => null,
      stop: () => undefined,
    }
    return useAgentConversation(conversation, deps)
  }

export const createTab = (
  createState: (deps: AgentTabDeps) => AgentTabState,
  size = { width: '100vw', height: '100vh' },
  host: HostOptions = {},
) =>
  defineComponent({
    name: 'AgentKindTab',
    setup() {
      const { kind } = createAgentKind(createHost(host).host, createState, AgentTab)
      const state = kind.open!('', 'agent:story')
      return () => h('div', { style: size }, [h(AgentTab, { state })])
    },
  })

/** The notes of the vault the answers in the window link to. */
const VAULT: HostOptions = {
  focus: { path: 'Physics/Entropy.md', title: 'Entropy' },
  notes: {
    'name://Entropy': 'Physics/Entropy.md',
    "name://Landauer's principle": "Computation/Landauer's principle.md",
    'name://Boltzmann 1877': 'Reading/Boltzmann 1877.pdf',
    'name://Shannon entropy': 'Computation/Shannon entropy.md',
    "name://Maxwell's demon": "Physics/Maxwell's demon.md",
    'name://Free energy': 'Physics/Free energy.md',
  },
}

export const createPaneTab = (createState: (deps: AgentTabDeps) => AgentTabState) =>
  createTab(createState, { width: '100%', height: '100%' }, VAULT)
