/**
 * The agents a chat offers and the one a conversation chose: listed from the rows of the plugin, or from
 * what discovery found, and carried on the turns of that conversation.
 */
import { describe, expect, it, vi } from 'vitest'
import { DOMWrapper, mount, flushPromises } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import { MessageComposer } from '../message-composer'
import type {
  ConnectionHost,
  ConnectionRow,
  ConnectionRowOption,
  JsonValue,
} from '@numen/plugin-sdk'
import { createAgentList, useAgentChoice } from './agents'
import { createAgentKind } from './kind'
import { useAgentConversation, type AgentTabState } from './useAgentConversation'
import { useConversation } from '../thread'
import AgentTab from '../ui/AgentTab.vue'
import { createAgentConnections, createHost, failWith, say, type AgentListing } from '../fixtures'
import { t } from '../lib/t'

const FIELDS = [
  { key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: false },
  { key: 'reasoning', title: 'Reasoning', optionsFrom: 'llm.reasoning', isRequired: false },
]

const row = (
  connectionId: string,
  connectionName: string,
  options: Readonly<Record<string, string>> = {},
): ConnectionRow => ({ connectionId, connectionName, options, fields: FIELDS })

const MODELS: Readonly<Record<string, readonly { value: string; title: string }[]>> = {
  'c-orchard': [
    { value: 'pear-large', title: 'Pear Large' },
    { value: 'pear-small', title: 'Pear Small' },
  ],
  'c-meadow': [{ value: 'clover', title: 'Clover' }],
  'c-lantern': [{ value: 'c-meadow|clover', title: 'Meadow / Clover' }],
}

const REASONING: Readonly<Record<string, readonly { value: string; title: string }[]>> = {
  'pear-large': [
    { value: 'low', title: 'Low' },
    { value: 'high', title: 'High' },
  ],
}

const listOptions: NonNullable<AgentListing['listOptions']> = (connectionId, field, options) => {
  const listed =
    field === 'model' ? MODELS[connectionId] : (REASONING[options['model'] ?? ''] ?? [])
  return (listed ?? []).map((one) => ({ ...one, group: '' }))
}

const waitTask = () => new Promise<void>((resolve) => setTimeout(resolve, 0))

type TaskAnswer = Parameters<typeof createAgentConnections>[0]

const createChat = async (
  rows: readonly ConnectionRow[],
  {
    isPickerOpened = true,
    answer = { frames: [say('Twelve.')] },
  }: { readonly isPickerOpened?: boolean; readonly answer?: TaskAnswer } = {},
) => {
  const asked: string[] = []
  const connections = createAgentConnections(answer, {
    rows,
    listOptions: (connectionId, field, options) => {
      asked.push(`${connectionId} ${field}`)
      return listOptions(connectionId, field, options)
    },
  })
  const list = createAgentList(connections.host)
  await list.reload()
  const choice = useAgentChoice(connections.host, list)
  const conversation = useConversation({
    connections: connections.host,
    conversation: 'conversation:orchard',
    paint: (draw) => draw(),
    getPreferredRow: choice.getPreferredRow,
  })
  await waitTask()
  if (isPickerOpened) await choice.listChoices()
  await waitTask()
  return { choice, conversation, calls: connections.calls, asked }
}

const readOptions = (choice: Awaited<ReturnType<typeof createChat>>['choice']) =>
  choice.offered.options.value.map((one) => `${one.agentTitle} · ${one.modelTitle}`)

describe('the agents a chat offers', () => {
  it('keeps the new reasoning levels when the previous model answers late', async () => {
    let resolveOld!: (options: readonly ConnectionRowOption[]) => void
    const old = new Promise<readonly ConnectionRowOption[]>((resolve) => {
      resolveOld = resolve
    })
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [row('c-orchard', 'Orchard agent', { model: 'pear-large', reasoning: 'high' })],
        listOptions: (connectionId, field, options) => {
          if (field === 'reasoning') {
            if (options['model'] === 'pear-large') return old
            return [{ value: 'short', title: 'Short', group: '' }]
          }
          return listOptions(connectionId, field, options)
        },
      },
    )
    const list = createAgentList(host)
    await list.reload()
    const choice = useAgentChoice(host, list)
    expect(choice.offered.reasoningLevels.value).toStrictEqual([{ id: 'high', title: 'high' }])
    choice.selectModel(choice.offered.options.value[1]!)
    await flushPromises()
    resolveOld([{ value: 'high', title: 'High', group: '' }])
    await flushPromises()
    expect(choice.offered.reasoningLevels.value).toStrictEqual([{ id: 'short', title: 'Short' }])
    expect(choice.selected.reasoningId.value).toBe('')
    expect(choice.getPreferredRow()?.options).toStrictEqual({ model: 'pear-small' })
    choice.stopReasoning()
  })

  it('are the rows of the plugin, each with the models of its type and the model of its row first', async () => {
    const { choice } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ])

    expect(readOptions(choice)).toStrictEqual([
      'Orchard agent · Pear Small',
      'Orchard agent · Pear Large',
      'Meadow agent · Clover',
    ])
    expect(choice.offered.isAgentMissing.value).toBe(false)
  })

  it('list the models of every agent and the reasoning levels of the choice before a picker opens', async () => {
    const { choice, asked } = await createChat(
      [
        row('c-orchard', 'Orchard agent', { model: 'pear-large' }),
        row('c-meadow', 'Meadow agent', { model: 'clover' }),
      ],
      { isPickerOpened: false },
    )

    expect([...asked].sort()).toStrictEqual([
      'c-meadow model',
      'c-orchard model',
      'c-orchard reasoning',
    ])
    expect(readOptions(choice)).toStrictEqual([
      'Orchard agent · Pear Large',
      'Orchard agent · Pear Small',
      'Meadow agent · Clover',
    ])
    expect(choice.offered.reasoningLevels.value.map((one) => one.title)).toStrictEqual([
      'Low',
      'High',
    ])
  })

  it('are pending until the answer of their own models', async () => {
    const answers = new Map<string, (listed: readonly { value: string; title: string }[]) => void>()
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [
          row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
          row('c-meadow', 'Meadow agent', { model: 'clover' }),
        ],
        listOptions: (connectionId, field) =>
          field === 'model'
            ? new Promise((resolve) =>
                answers.set(connectionId, (listed) =>
                  resolve(listed.map((one) => ({ ...one, group: '' }))),
                ),
              )
            : [],
      },
    )
    const list = createAgentList(host)
    const listing = list.reload()
    const choice = useAgentChoice(host, list)
    await vi.waitFor(() => expect(answers.size).toBe(2))
    expect(choice.offered.pendingAgentIds.value).toStrictEqual(['c-orchard', 'c-meadow'])

    answers.get('c-meadow')!([{ value: 'clover', title: 'Clover' }])
    await vi.waitFor(() =>
      expect(choice.offered.pendingAgentIds.value).toStrictEqual(['c-orchard']),
    )
    expect(readOptions(choice)).toStrictEqual([
      'Orchard agent · pear-small',
      'Meadow agent · Clover',
    ])

    answers.get('c-orchard')!([{ value: 'pear-small', title: 'Pear Small' }])
    await listing
    expect(choice.offered.pendingAgentIds.value).toStrictEqual([])
    expect(readOptions(choice)).toStrictEqual([
      'Orchard agent · Pear Small',
      'Meadow agent · Clover',
    ])
  })

  it('keeps the open reasoning menu through a background refresh of the same model', async () => {
    const current = row('c-orchard', 'Orchard agent', { model: 'pear-large' })
    const { host } = createAgentConnections({ frames: [] }, { rows: [current], listOptions })
    const connections = { ...host, listRows: async () => [{ ...current }] }
    const list = createAgentList(connections)
    await list.reload()
    const choice = useAgentChoice(connections, list)
    const wrapper = mount(() =>
      h(MessageComposer, {
        choices: { reasoningLevels: choice.offered.reasoningLevels.value },
        onSelectReasoning: choice.selectReasoningLevel,
      }),
    )
    try {
      await flushPromises()
      await wrapper.get('button[aria-label="Reasoning"]').trigger('click')
      const menu = () => wrapper.getComponent({ name: 'Menu' })
      expect(menu().props('isOpen')).toBe(true)

      const high = new DOMWrapper(document.body)
        .get('[role="menu"][aria-label="Reasoning"]')
        .findAll('[role="menuitemradio"]')[1]!
      await high.trigger('mouseenter')
      await high.trigger('mousemove', { clientX: 10, clientY: 20 })
      await list.reload()
      await flushPromises()
      expect(menu().props('isOpen')).toBe(true)
      await high.trigger('click')
      expect(choice.selected.reasoningId.value).toBe('high')
      expect(menu().props('isOpen')).toBe(false)
    } finally {
      choice.stopReasoning()
      wrapper.unmount()
    }
  })

  it('retains reasoning levels after a failed refresh until the provider confirms an empty list', async () => {
    const current = row('c-orchard', 'Orchard agent', { model: 'pear-large' })
    const levels = vi
      .fn()
      .mockResolvedValueOnce(await listOptions('c-orchard', 'reasoning', current.options))
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([])
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [current],
        listOptions: (id, field, options) =>
          field === 'reasoning' ? levels() : listOptions(id, field, options),
      },
    )
    const connections = { ...host, listRows: async () => [{ ...current }] }
    const list = createAgentList(connections)
    await list.reload()
    const choice = useAgentChoice(connections, list)
    try {
      await flushPromises()
      await list.reload()
      await flushPromises()
      expect(choice.offered.reasoningLevels.value.map(({ id }) => id)).toEqual(['low', 'high'])
      await choice.listChoices()
      await flushPromises()
      expect(choice.offered.reasoningLevels.value).toEqual([])
    } finally {
      choice.stopReasoning()
    }
  })

  it('stay listed through a reload, with the models listed before', async () => {
    const CLOVER = [{ value: 'clover', title: 'Clover', group: '' }]
    let modelAnswers = 0
    let answerAgain = (): void => {
      throw new Error('the reload did not ask for the models again')
    }
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [row('c-meadow', 'Meadow agent', { model: 'clover' })],
        listOptions: (_, field) => {
          if (field !== 'model') return []
          modelAnswers += 1
          if (modelAnswers === 1) return CLOVER
          return new Promise((resolve) => {
            answerAgain = () => resolve(CLOVER)
          })
        },
      },
    )
    const list = createAgentList(host)
    const choice = useAgentChoice(host, list)
    await choice.listChoices()

    const reloading = list.reload()
    await vi.waitFor(() => expect(modelAnswers).toBe(2))
    expect(choice.offered.pendingAgentIds.value).toStrictEqual([])
    expect(readOptions(choice)).toStrictEqual(['Meadow agent · Clover'])
    answerAgain()
    await reloading
  })

  it('offer each connection once where two rows name it', async () => {
    const { choice } = await createChat([
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
      row('c-meadow', 'Meadow agent', { model: 'clover-mini' }),
    ])

    expect(readOptions(choice)).toStrictEqual(['Meadow agent · Clover'])
  })

  it('are the connections discovery found, whose rows name no model, with the default model first', async () => {
    const { choice } = await createChat([row('c-orchard', 'Orchard agent')])

    expect(readOptions(choice)).toStrictEqual([
      `Orchard agent · ${t('composer.defaultModel')}`,
      'Orchard agent · Pear Large',
      'Orchard agent · Pear Small',
    ])
  })

  it('send through the first listed model when the first agent requires a model', async () => {
    const lantern: ConnectionRow = {
      connectionId: 'c-lantern',
      connectionName: 'Lantern agent',
      options: {},
      fields: [{ key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: true }],
    }
    const { choice } = await createChat([lantern, row('c-orchard', 'Orchard agent')], {
      isPickerOpened: false,
    })

    expect(choice.getPreferredRow()).toStrictEqual({
      connectionId: 'c-lantern',
      options: { model: 'c-meadow|clover' },
      isExclusive: true,
    })
    await choice.listChoices()

    expect(readOptions(choice)).toStrictEqual([
      'Lantern agent · Meadow / Clover',
      `Orchard agent · ${t('composer.defaultModel')}`,
      'Orchard agent · Pear Large',
      'Orchard agent · Pear Small',
    ])
  })

  it('show the first agent with the model of its row as the one that answers, until one is chosen', async () => {
    const { choice } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-large', reasoning: 'high' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ])

    expect(choice.selected.agentId.value).toBe('c-orchard')
    expect(choice.selected.modelId.value).toBe('pear-large')
    expect(choice.offered.reasoningLevels.value.map((one) => one.title)).toStrictEqual([
      'Low',
      'High',
    ])
    expect(choice.selected.reasoningId.value).toBe('high')
  })

  it('are missing where the plugin has no row and discovery found none', async () => {
    const { choice } = await createChat([])

    expect(choice.offered.options.value).toStrictEqual([])
    expect(choice.offered.isAgentMissing.value).toBe(true)
  })

  it('are not offered by connections that list no rows', async () => {
    const { host } = createAgentConnections({ frames: [] })
    const list = createAgentList(host)
    await list.reload()
    const choice = useAgentChoice(host, list)

    expect(choice.offered.options.value).toStrictEqual([])
    expect(choice.offered.isAgentMissing.value).toBe(false)
  })
})

describe('the turns of a conversation', () => {
  it('ask the rows in their order while no agent is chosen', async () => {
    const { conversation, calls } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ])

    await conversation.ask('How many pear trees?')

    expect(calls[0]?.options?.preferred).toBeUndefined()
  })

  it('go only to the agent and model chosen', async () => {
    const { choice, conversation, calls } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-small', reasoning: 'low' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ])
    const meadow = choice.offered.options.value.find((one) => one.agentId === 'c-meadow')!

    choice.selectModel(meadow)
    await conversation.ask('How many pear trees?')

    expect(calls[0]?.options?.preferred).toStrictEqual({
      connectionId: 'c-meadow',
      options: { model: 'clover' },
      isExclusive: true,
    })
    expect(choice.selected.agentId.value).toBe('c-meadow')
  })

  it('show the failure of the agent chosen, and no other agent answers', async () => {
    const { choice, conversation, calls } = await createChat(
      [
        row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
        row('c-meadow', 'Meadow agent', { model: 'clover' }),
      ],
      {
        answer: (_, options) =>
          options?.preferred?.isExclusive
            ? {
                end: failWith('allFailed', { connectionName: 'Meadow agent', code: 'unavailable' }),
              }
            : { frames: [say('Orchard counts twelve.')] },
      },
    )
    choice.selectModel(choice.offered.options.value.find((one) => one.agentId === 'c-meadow')!)

    await conversation.ask('How many clover fields?')

    expect(calls).toHaveLength(1)
    const responses = conversation.turns.value.filter((turn) => turn.voice === 'response')
    expect(responses.map((turn) => [turn.text, turn.state])).toStrictEqual([
      ['Meadow agent: unavailable', 'failed'],
    ])
  })

  it('of a new conversation go only to the agent and model chosen last', async () => {
    const { host, calls } = createAgentConnections(
      { frames: [say('Twelve.')] },
      {
        rows: [
          row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
          row('c-meadow', 'Meadow agent', { model: 'clover' }),
        ],
        listOptions,
      },
    )
    const list = createAgentList(host)
    await list.reload()
    const first = useAgentChoice(host, list)
    await first.listChoices()
    await waitTask()
    first.selectModel(first.offered.options.value.find((one) => one.agentId === 'c-meadow')!)

    const second = useAgentChoice(host, list)
    const conversation = useConversation({
      connections: host,
      conversation: 'conversation:meadow',
      paint: (draw) => draw(),
      getPreferredRow: second.getPreferredRow,
    })
    await conversation.ask('How many clover fields?')

    expect(second.selected.agentId.value).toBe('c-meadow')
    expect(calls[0]?.options?.preferred).toStrictEqual({
      connectionId: 'c-meadow',
      options: { model: 'clover' },
      isExclusive: true,
    })
  })

  it('carry the reasoning level chosen for the model chosen', async () => {
    const { choice, conversation, calls } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-small', reasoning: 'low' }),
    ])
    const large = choice.offered.options.value.find((one) => one.modelId === 'pear-large')!

    choice.selectModel(large)
    await nextTick()
    await waitTask()
    expect(choice.offered.reasoningLevels.value.map((one) => one.id)).toStrictEqual(['low', 'high'])
    expect(choice.selected.reasoningId.value).toBe('')
    choice.selectReasoningLevel('high')
    await conversation.ask('How many pear trees?')

    expect(calls[0]?.options?.preferred).toStrictEqual({
      connectionId: 'c-orchard',
      options: { model: 'pear-large', reasoning: 'high' },
      isExclusive: true,
    })
  })

  it('carry a reasoning level chosen on the agent in force without a model chosen', async () => {
    const { choice, conversation, calls } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-large', reasoning: 'low' }),
    ])

    choice.selectReasoningLevel('high')
    await conversation.ask('How many pear trees?')

    expect(calls[0]?.options?.preferred).toStrictEqual({
      connectionId: 'c-orchard',
      options: { model: 'pear-large', reasoning: 'high' },
      isExclusive: true,
    })
  })
})

const LANTERN_FIELDS = [
  { key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: true },
]

const LANTERN_ROWS: readonly ConnectionRow[] = [
  row('c-orchard', 'Orchard agent', { model: 'pear-small' }),
  {
    connectionId: 'c-lantern',
    connectionName: 'Lantern agent',
    options: {},
    fields: LANTERN_FIELDS,
  },
]

const startWindow = (rows: readonly ConnectionRow[], models = listOptions) => {
  const { host, calls } = createAgentConnections(
    { frames: [say('Twelve.')] },
    { rows, listOptions: models },
  )
  const list = createAgentList(host)
  const chats = createAgentKind(
    createHost().host,
    (deps) => {
      const choice = useAgentChoice(host, list)
      const conversation = useConversation({
        connections: host,
        conversation: `conversation:${calls.length}`,
        paint: (draw) => draw(),
        getPreferredRow: choice.getPreferredRow,
      })
      return useAgentConversation(conversation, deps, choice)
    },
    AgentTab,
  )
  const open = (id: string, saved?: JsonValue): AgentTabState => chats.kind.open!('', id, saved)
  return { list, kind: chats.kind, open, calls }
}

const saveWithLanternModel = async () => {
  const before = startWindow(LANTERN_ROWS)
  await before.list.reload()
  const tab = before.open('agent:1')
  await tab.agents!.listChoices()
  await waitTask()
  tab.agents!.selectModel(
    tab.agents!.offered.options.value.find((one) => one.modelId === 'c-meadow|clover')!,
  )
  return before.kind.getState!(tab)
}

describe('a choice saved before a restart', () => {
  it('restores explicit reasoning for the first turn before opening a picker', async () => {
    const rows = [row('c-orchard', 'Orchard agent', { model: 'pear-large', reasoning: 'low' })]
    const before = startWindow(rows)
    await before.list.reload()
    const tab = before.open('agent:1')
    tab.agents!.selectReasoningLevel('high')
    const saved = JSON.parse(JSON.stringify(before.kind.getState!(tab)))

    const after = startWindow(rows)
    const restored = after.open('agent:1', saved)
    await after.list.reload()
    await restored.conversation.ask('Count the trees.')
    expect(after.calls[0]?.options?.preferred?.options).toEqual({
      model: 'pear-large',
      reasoning: 'high',
    })
    expect(restored.agents!.selected.reasoningId.value).toBe('high')
    expect(after.open('agent:2').agents!.selected.reasoningId.value).toBe('low')
  })

  it('is the connection and the model of the agent the conversation chose', async () => {
    const saved = await saveWithLanternModel()

    expect(saved).toMatchObject({
      model: { connectionId: 'c-lantern', modelId: 'c-meadow|clover' },
    })
  })

  it('is restored to its conversation and is the choice of a new one', async () => {
    const saved = await saveWithLanternModel()

    const after = startWindow(LANTERN_ROWS)
    await after.list.reload()
    const restored = after.open('agent:1', JSON.parse(JSON.stringify(saved)))
    await waitTask()
    await waitTask()
    const fresh = after.open('agent:2')
    await restored.conversation.ask('How many clover fields?')

    expect(restored.agents!.selected.modelId.value).toBe('c-meadow|clover')
    expect(fresh.agents!.selected.modelId.value).toBe('c-meadow|clover')
    expect(after.calls[0]?.options?.preferred).toStrictEqual({
      connectionId: 'c-lantern',
      options: { model: 'c-meadow|clover' },
      isExclusive: true,
    })
  })

  it('keeps each tab selection across a restart with an empty catalog', async () => {
    const before = startWindow(LANTERN_ROWS)
    await before.list.reload()
    const first = before.open('agent:1')
    const second = before.open('agent:2')
    await first.agents!.listChoices()
    first.agents!.selectModel(
      first.agents!.offered.options.value.find((one) => one.modelId === 'c-meadow|clover')!,
    )
    second.agents!.selectModel(
      second.agents!.offered.options.value.find((one) => one.modelId === 'pear-large')!,
    )
    const snapshots = [first, second].map((tab) =>
      JSON.parse(JSON.stringify(before.kind.getState!(tab))),
    )

    let isCatalogReady = false
    const after = startWindow(LANTERN_ROWS, (...args) =>
      isCatalogReady ? listOptions(...args) : [],
    )
    const restored = snapshots.map((saved, index) => after.open(`agent:${index + 1}`, saved))
    await after.list.reload()
    expect(restored.map((tab) => tab.agents!.selected.modelId.value)).toEqual([
      'c-meadow|clover',
      'pear-large',
    ])
    expect(restored.map((tab) => after.kind.getState!(tab))).toEqual(snapshots)
    await restored[0]!.conversation.ask('Which model answers?')
    expect(after.calls[0]?.options?.preferred?.options?.['model']).toBe('c-meadow|clover')

    isCatalogReady = true
    await restored[0]!.agents!.listChoices()
    expect(readOptions(restored[0]!.agents!)).toContain('Lantern agent · Meadow / Clover')
  })

  it('uses an available agent while retaining the tab selection when its connection is missing', async () => {
    const saved = await saveWithLanternModel()

    const after = startWindow([row('c-orchard', 'Orchard agent', { model: 'pear-small' })])
    await after.list.reload()
    const restored = after.open('agent:1', JSON.parse(JSON.stringify(saved)))
    await waitTask()

    expect(after.kind.getState!(restored)).toEqual(saved)
    expect(restored.agents!.selected.agentId.value).toBe('c-orchard')
  })
})

describe('a model listing that fails', () => {
  it('keeps the current models when an older listing succeeds last', async () => {
    let resolveOld!: (options: readonly ConnectionRowOption[]) => void
    const old = new Promise<readonly ConnectionRowOption[]>((resolve) => {
      resolveOld = resolve
    })
    const host: ConnectionHost = {
      ...createAgentConnections({ frames: [] }).host,
      listRows: async () => [row('c-meadow', 'Meadow agent', { model: 'clover' })],
      listRowOptions: vi
        .fn()
        .mockReturnValueOnce(old)
        .mockResolvedValue([{ value: 'clover', title: 'New clover', group: '' }]),
    }
    const list = createAgentList(host)
    const first = list.reload()
    await flushPromises()
    await list.reload()
    resolveOld([{ value: 'clover', title: 'Old clover', group: '' }])
    await first
    expect(list.agents.value?.[0]?.models[0]?.modelTitle).toBe('New clover')
  })

  it('retries a single failed agent and stops asking once both answer', async () => {
    let isOffline = true
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [row('c-orchard', 'Orchard agent'), row('c-meadow', 'Meadow agent')],
        listOptions: (connectionId, field, options) => {
          if (connectionId === 'c-meadow' && isOffline) throw new Error('offline')
          return listOptions(connectionId, field, options)
        },
      },
    )
    const listRows = vi.fn(host.listRows!)
    const list = createAgentList({ ...host, listRows })
    await list.reload()
    expect(list.agents.value?.map((agent) => agent.isFailed)).toStrictEqual([false, true])
    isOffline = false
    await list.listModels()
    await list.listModels()
    expect(listRows).toHaveBeenCalledTimes(2)
    expect(list.agents.value?.map((agent) => agent.isFailed)).toStrictEqual([false, false])
  })

  it('keeps a saved model listed once and clears its reasoning when the agent leaves', async () => {
    const rows = [
      row('c-orchard', 'Orchard agent', { model: 'pear-large', reasoning: 'low' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ]
    const { host } = createAgentConnections({ frames: [] }, { rows, listOptions })
    const list = createAgentList(host)
    await list.reload()
    const choice = useAgentChoice(host, list)
    choice.persistence.restoreChoice({ agentId: 'c-orchard', modelId: 'pear-small' }, 'high')
    expect(readOptions(choice).filter((option) => option.endsWith('Pear Small'))).toHaveLength(1)
    rows.shift()
    await list.reload()
    expect(choice.selected.agentId.value).toBe('c-meadow')
    expect(choice.selected.reasoningId.value).toBe('')
    expect(choice.getPreferredRow()?.options).toStrictEqual({ model: 'clover' })
    rows.pop()
    await list.reload()
    expect(choice.selected.agentId.value).toBe('')
    expect(choice.selected.modelId.value).toBe('')
    expect(choice.selected.canSubmit.value).toBe(false)
    expect(choice.getPreferredRow()).toBeUndefined()
  })

  it('keeps an agent without discovery on the default model', async () => {
    const { host } = createAgentConnections({ frames: [] })
    const list = createAgentList(host)
    await list.listModels()
    const choice = useAgentChoice(host, list)
    expect(list.agents.value).toBeNull()
    expect(choice.selected.canSubmit.value).toBe(true)
    expect(choice.getPreferredRow()).toBeUndefined()
  })

  it('disables submission for a required empty choice even with another agent available', async () => {
    const required = {
      ...row('c-orchard', 'Orchard agent'),
      fields: [{ key: 'model', title: 'Model', optionsFrom: 'llm.models', isRequired: true }],
    }
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [required, row('c-meadow', 'Meadow agent', { model: 'clover' })],
        listOptions: (id, field, options) =>
          id === 'c-orchard' ? [] : listOptions(id, field, options),
      },
    )
    const list = createAgentList(host)
    await list.reload()
    const choice = useAgentChoice(host, list)
    expect(choice.selected.agentId.value).toBe('c-meadow')
    expect(choice.selected.canSubmit.value).toBe(true)
    choice.persistence.restoreChoice({ agentId: 'c-orchard', modelId: '' })
    expect(choice.selected.canSubmit.value).toBe(false)
    expect(choice.getPreferredRow()?.options).toStrictEqual({})
  })

  it('keeps the new model list when an older request fails', async () => {
    let rejectOld!: (error: Error) => void
    const old = new Promise<readonly ConnectionRowOption[]>((_, reject) => {
      rejectOld = reject
    })
    const listRowOptions = vi
      .fn()
      .mockReturnValueOnce(old)
      .mockResolvedValue([{ value: 'pear-large', title: 'Pear Large', group: '' }])
    const host: ConnectionHost = {
      ...createAgentConnections({ frames: [] }).host,
      listRows: async () => [row('c-orchard', 'Orchard agent', { model: 'pear-large' })],
      listRowOptions,
    }
    const list = createAgentList(host)
    const first = list.reload()
    await flushPromises()
    await list.listModels()
    expect(listRowOptions).toHaveBeenCalledTimes(1)
    await list.reload()
    rejectOld(new Error('the first request failed'))
    await first
    await list.listModels()
    expect(listRowOptions).toHaveBeenCalledTimes(2)
    expect(list.agents.value?.[0]?.models[0]?.modelTitle).toBe('Pear Large')
    expect(list.agents.value?.[0]?.isFailed).toBe(false)
  })

  it('retries an empty model list among other agents with models', async () => {
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [row('c-orchard', 'Orchard agent'), row('c-meadow', 'Meadow agent')],
        listOptions: (connectionId, field, options) =>
          connectionId === 'c-orchard' ? [] : listOptions(connectionId, field, options),
      },
    )
    const listRows = vi.fn(host.listRows!)
    const list = createAgentList({ ...host, listRows })
    await list.reload()
    await list.listModels()
    expect(listRows).toHaveBeenCalledTimes(2)
  })

  it('keeps the choices of agents without a model field', async () => {
    const { host } = createAgentConnections({ frames: [] })
    const listRows = vi.fn(async () => [
      { ...row('c-meadow', 'Meadow agent', { tone: 'brief' }), fields: [] },
    ])
    const connections = { ...host, listRows }
    const list = createAgentList(connections)
    await list.reload()
    const choice = useAgentChoice(connections, list)
    await choice.listChoices()
    expect(listRows).toHaveBeenCalledTimes(1)
    expect(choice.selected.modelId.value).toBe('')
    expect(choice.selected.canSubmit.value).toBe(true)
    choice.selectModel(choice.offered.options.value[0]!)
    expect(choice.getPreferredRow()?.options).toStrictEqual({ tone: 'brief' })
    choice.stopReasoning()
  })

  it('keeps a saved model in the list of its own agent alone', async () => {
    const { choice } = await createChat([
      row('c-orchard', 'Orchard agent', { model: 'pear-large' }),
      row('c-meadow', 'Meadow agent', { model: 'clover' }),
    ])
    choice.persistence.restoreChoice({ agentId: 'c-meadow', modelId: 'older-clover' })
    expect(readOptions(choice)).toStrictEqual([
      'Orchard agent · Pear Large',
      'Orchard agent · Pear Small',
      'Meadow agent · Clover',
      'Meadow agent · older-clover',
    ])
    expect(choice.selected.canSubmit.value).toBe(true)
    expect(choice.getPreferredRow()?.options).toStrictEqual({ model: 'older-clover' })
  })

  it('keeps the choice restored for its agent, and marks the agent as failed, not pending', async () => {
    const saved = await saveWithLanternModel()

    const after = startWindow(LANTERN_ROWS, (connectionId, field, options) => {
      if (connectionId === 'c-lantern' && field === 'model') throw new Error('the agent is offline')
      return listOptions(connectionId, field, options)
    })
    await after.list.reload()
    const restored = after.open('agent:1', JSON.parse(JSON.stringify(saved)))
    await waitTask()
    await waitTask()
    const fresh = after.open('agent:2')

    expect(restored.agents!.persistence.getChosen()).toStrictEqual({
      agentId: 'c-lantern',
      modelId: 'c-meadow|clover',
    })
    expect(after.kind.getState!(restored)).toMatchObject({
      model: { connectionId: 'c-lantern', modelId: 'c-meadow|clover' },
    })
    expect(fresh.agents!.persistence.getChosen()).toStrictEqual({
      agentId: 'c-lantern',
      modelId: 'c-meadow|clover',
    })
    expect(readOptions(restored.agents!)).toContain('Lantern agent · c-meadow|clover')
    expect(restored.agents!.offered.failedAgentIds.value).toStrictEqual(['c-lantern'])
    expect(restored.agents!.offered.pendingAgentIds.value).toStrictEqual([])
  })

  it('lists the models again on the next picker open after a failed listing', async () => {
    let isOffline = true
    const { host } = createAgentConnections(
      { frames: [] },
      {
        rows: [row('c-meadow', 'Meadow agent', { model: 'clover' })],
        listOptions: (connectionId, field, options) => {
          if (field === 'model' && isOffline) throw new Error('the agent is offline')
          return listOptions(connectionId, field, options)
        },
      },
    )
    const list = createAgentList(host)
    const choice = useAgentChoice(host, list)
    await choice.listChoices()
    expect(choice.offered.failedAgentIds.value).toStrictEqual(['c-meadow'])

    isOffline = false
    await choice.listChoices()

    expect(choice.offered.failedAgentIds.value).toStrictEqual([])
    expect(readOptions(choice)).toStrictEqual(['Meadow agent · Clover'])
  })

  it('withholds submission while rows are reloading after a settings change', async () => {
    let releaseReload!: (rows: readonly ConnectionRow[]) => void
    const modelResolvers: ((options: readonly ConnectionRowOption[]) => void)[] = []
    let call = 0
    const host: ConnectionHost = {
      ...createAgentConnections({ frames: [] }).host,
      listRows: () => {
        call++
        if (call === 1) return Promise.resolve([row('c-old', 'Old agent', { model: 'old-model' })])
        return new Promise<readonly ConnectionRow[]>((resolve) => {
          releaseReload = resolve
        })
      },
      listRowOptions: () =>
        new Promise<readonly ConnectionRowOption[]>((resolve) => {
          modelResolvers.push(resolve)
        }),
    }
    const list = createAgentList(host)
    const choice = useAgentChoice(host, list)

    const initial = list.reload()
    await flushPromises()
    expect(choice.selected.canSubmit.value).toBe(true)
    expect(choice.selected.agentId.value).toBe('c-old')

    const reloading = list.reload()
    expect(choice.selected.canSubmit.value).toBe(false)

    releaseReload([row('c-new', 'New agent', { model: 'new-model' })])
    await flushPromises()
    expect(choice.selected.agentId.value).toBe('c-new')
    expect(choice.selected.modelId.value).toBe('new-model')
    expect(choice.selected.canSubmit.value).toBe(true)

    for (const resolve of modelResolvers) resolve([])
    await Promise.all([initial, reloading])
  })

  it('keeps submission withheld when an older row reload settles during a newer reload', async () => {
    const resolvers: ((rows: readonly ConnectionRow[]) => void)[] = []
    const host: ConnectionHost = {
      ...createAgentConnections({ frames: [] }).host,
      listRows: () =>
        new Promise<readonly ConnectionRow[]>((resolve) => {
          resolvers.push(resolve)
        }),
      listRowOptions: () => Promise.resolve([]),
    }
    const list = createAgentList(host)
    const choice = useAgentChoice(host, list)

    const first = list.reload()
    const second = list.reload()
    expect(choice.selected.canSubmit.value).toBe(false)

    resolvers[0]!([row('c-stale', 'Stale agent', { model: 'stale' })])
    await flushPromises()
    expect(choice.selected.canSubmit.value).toBe(false)

    resolvers[1]!([row('c-fresh', 'Fresh agent', { model: 'fresh' })])
    await Promise.all([first, second])
    expect(choice.selected.agentId.value).toBe('c-fresh')
    expect(choice.selected.canSubmit.value).toBe(true)
  })
})
