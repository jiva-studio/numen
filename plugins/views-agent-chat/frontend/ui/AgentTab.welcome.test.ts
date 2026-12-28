/**
 * The heading of a new conversation: the Numen logo for the agent of Numen, and the name of the
 * connection for every other agent.
 */
import { defineComponent, h } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import type { ConnectionRow } from '@numen/plugin-sdk'
import { chathistorytest } from '@numen/plugin-sdk/contracts/testing'
import { createAgentConnections } from '../fixtures'
import { createAgentList, useAgentChoice } from '../model/agents'
import { useAgentConversation } from '../model/useAgentConversation'
import { useConversation } from '../thread'
import { WORDS } from '../words'
import AgentTab from './AgentTab.vue'

const NUMEN_AGENT = 'md.numen.agents.numen/numen'
const ORCHARD_AGENT = 'org.example.agents/orchard'
const chatId = 'a0bc98ef-5049-4a38-8ce4-67c774afa801'

type TypedRow = ConnectionRow & { readonly typeId: string }

const createRow = (typeId: string, connectionName: string): TypedRow => ({
  connectionId: 'c-agent',
  connectionName,
  typeId,
  options: {},
  fields: [],
})

const mounted: VueWrapper[] = []

afterEach(() => {
  for (const one of mounted.splice(0)) one.unmount()
})

const mountHeading = async (rows: readonly ConnectionRow[]) => {
  const { host } = createAgentConnections({}, { rows })
  const list = createAgentList(host, WORDS)
  await list.reload()
  const wrapper = mount(
    defineComponent({
      setup() {
        const state = useAgentConversation(
          useConversation({
            connections: host,
            words: WORDS,
            conversation: chatId,
            paint: (draw) => draw(),
          }),
          {
            openFile: () => undefined,
            openFileAt: () => undefined,
            openFileAdjacent: () => undefined,
            resolveLinks: async () => [],
            openSettings: () => undefined,
            history: {
              api: chathistorytest.createMemoryArchive(),
              chatId,
              search: async () => ({ ok: true, value: [] }),
              open: async () => undefined,
              start: async () => undefined,
              close: () => undefined,
            },
          },
          useAgentChoice(host, list),
        )
        return () => h(AgentTab, { state })
      },
    }),
  )
  mounted.push(wrapper)
  await flushPromises()
  return wrapper.get('h1')
}

describe('the heading of a new conversation', () => {
  it('is the name of the connection for another agent, also when the name is Numen', async () => {
    const heading = await mountHeading([createRow(ORCHARD_AGENT, 'Numen')])

    expect(heading.find('img').exists()).toBe(false)
    expect(heading.text()).toBe('Numen')
  })

  it.each(['Numen', 'Research assistant'])(
    'is the logo for the agent of Numen when its connection has the name "%s"',
    async (name) => {
      const heading = await mountHeading([createRow(NUMEN_AGENT, name)])

      expect(heading.find('img').exists()).toBe(true)
    },
  )

  it('is the logo when no agent is connected', async () => {
    const heading = await mountHeading([])

    expect(heading.find('img').exists()).toBe(true)
  })
})
