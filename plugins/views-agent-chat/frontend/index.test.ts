import { describe, expect, it, vi } from 'vitest'
import {
  SETTINGS_OPEN_COMMAND,
  type ConnectionRow,
  type TabKindRegistration,
  type VaultRelations,
} from '@numen/plugin-sdk'
import {
  createMockHostServices,
  createMockPluginContext,
  type MockHostServices,
  type MockPluginContext,
} from '@numen/plugin-sdk/testing'
import plugin, { activate, AgentTab, AGENT, ConversationView } from './index'
import { CONVERSATION_VIEW } from './types'
import { createAgentConnections, createHost, say, type AgentListing } from './fixtures'
import type { AgentTabState } from './model/useAgentConversation'

const PLUGIN_ID = 'md.numen.views.agent.chat'

const createWindow = () => {
  let getKinds = (): readonly TabKindRegistration[] => []
  const tabOpens: (readonly [string, string])[] = []
  const tabs: { id: string; kind: string; state: object }[] = []
  const openTab = async (kind: string, path: string): Promise<string> => {
    const registration = getKinds().find((one) => one.kind === kind)!
    tabOpens.push([kind, path])
    const id = `${kind}-${tabs.length}`
    tabs.push({ id, kind, state: registration.open!(path, id) })
    return id
  }
  const navigateTab = async (kind: string, path: string): Promise<string> => {
    const registration = getKinds().find((one) => one.kind === kind)!
    const last = tabs.filter((one) => one.kind === kind).at(-1)
    if (!last) return openTab(kind, path)
    await registration.navigate?.(last.state, path, '')
    return last.id
  }
  const bind = (ctx: { getRegisteredTabKinds(): TabKindRegistration[] }): void => {
    getKinds = () => ctx.getRegisteredTabKinds()
  }
  return { tabOpens, tabs, openTab, navigateTab, bind }
}

const createParts = (
  answer: Parameters<typeof createAgentConnections>[0] = { frames: [say('Twelve.')] },
  strip?: Pick<ReturnType<typeof createWindow>, 'openTab' | 'navigateTab'>,
  listing?: AgentListing,
): { ctx: MockPluginContext; services: MockHostServices } => {
  const { workspace, relations } = createHost()
  const ctx = createMockPluginContext({ pluginId: PLUGIN_ID })
  const services = createMockHostServices({
    workspace,
    relations: relations as unknown as VaultRelations,
    ...(strip ? { openTab: strip.openTab, navigateTab: strip.navigateTab } : {}),
  })
  const { host } = createAgentConnections(answer, listing)
  return { ctx, services: { ...services, work: { ...services.work, connections: host } } }
}

describe('view-agent-chat plugin', () => {
  it('registers the agent tab kind upon activation', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)

    const tabKinds = ctx.getRegisteredTabKinds()
    expect(tabKinds).toHaveLength(1)
    expect(tabKinds[0]?.kind).toBe(AGENT)
    expect(tabKinds[0]?.component).toBe(AgentTab)
    expect(tabKinds[0]?.open).toBeTypeOf('function')
  })

  it('declares the conversation view other plugins mount', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)

    expect(ctx.getRegisteredViews()).toStrictEqual([
      { capability: CONVERSATION_VIEW, component: ConversationView },
    ])
  })

  it('declares only the conversation view in the flashcards window, which offers no tabs', () => {
    const ctx = createMockPluginContext({ pluginId: PLUGIN_ID, target: 'desktop.flashcards' })
    const services = createMockHostServices()
    activate(ctx, services)

    expect(ctx.getRegisteredViews().map((one) => one.capability)).toStrictEqual([CONVERSATION_VIEW])
    expect(ctx.getRegisteredTabKinds()).toHaveLength(0)
    expect(ctx.getRegisteredCommands()).toHaveLength(0)
  })

  it('removes the agent tab kind when the plugin is disabled', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)

    ctx.dispose()

    expect(ctx.identity.subscriptions).toHaveLength(0)
    expect(ctx.getRegisteredTabKinds()).toHaveLength(0)
    expect(ctx.getRegisteredViews()).toHaveLength(0)
  })

  it('opens a tab whose conversation is its own', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)
    const kind = ctx.getRegisteredTabKinds()[0]!

    const first = kind.open!('', 'agent:1') as AgentTabState
    const second = kind.open!('', 'agent:2') as AgentTabState
    kind.receiveText!(first, 'what is this?')

    expect(first.draft.userQuestion.value).toBe('what is this?')
    expect(second.draft.userQuestion.value).toBe('')
  })

  it('answers a question of a tab through the connections of the plugin', async () => {
    const { ctx, services } = createParts({ frames: [say('Twelve pear trees.')] })
    activate(ctx, services)
    const state = ctx.getRegisteredTabKinds()[0]!.open!('', 'agent:1') as AgentTabState

    state.draft.send('How many pear trees?')
    while (state.conversation.isAnswerPending.value) await new Promise((go) => setTimeout(go, 0))

    expect(state.addresses.turns.value.map((turn) => turn.text)).toContain('Twelve pear trees.')
  })

  it('offers the agents of the plugin again once its agents setting changes', async () => {
    let rows: readonly ConnectionRow[] = []
    const { ctx, services } = createParts(undefined, undefined, {
      get rows() {
        return rows
      },
    })
    activate(ctx, services)
    const state = ctx.getRegisteredTabKinds()[0]!.open!('', 'agent:1') as AgentTabState
    await vi.waitFor(() => expect(state.agents?.offered.isAgentMissing.value).toBe(true))

    rows = [{ connectionId: 'c-orchard', connectionName: 'Orchard agent', options: {}, fields: [] }]
    ctx.setSetting('connections', [{ connection: 'c-orchard' }])

    await vi.waitFor(() => expect(state.agents?.selected.agentId.value).toBe('c-orchard'))
    expect(state.agents?.offered.isAgentMissing.value).toBe(false)
  })

  it('lists the agents again on a change of the connections while a tab is open', async () => {
    let rows: readonly ConnectionRow[] = []
    const listed: string[] = []
    const { ctx, services } = createParts(undefined, undefined, {
      get rows() {
        listed.push('rows')
        return rows
      },
    })
    const handlers = new Set<() => void>()
    const connections = {
      ...services.work.connections!,
      onChange: (handler: () => void) => {
        handlers.add(handler)
        return { dispose: () => handlers.delete(handler) }
      },
    }
    activate(ctx, { ...services, work: { ...services.work, connections } })
    const kind = ctx.getRegisteredTabKinds()[0]!
    const state = kind.open!('', 'agent:1') as AgentTabState
    kind.open!('', 'agent:2')
    await vi.waitFor(() => expect(state.agents?.offered.isAgentMissing.value).toBe(true))
    expect(listed).toStrictEqual(['rows'])

    rows = [{ connectionId: 'c-gemini', connectionName: 'Gemini CLI', options: {}, fields: [] }]
    for (const handler of handlers) handler()

    await vi.waitFor(() => expect(state.agents?.selected.agentId.value).toBe('c-gemini'))
    expect(listed).toStrictEqual(['rows', 'rows'])
  })

  it('opens the settings page of the plugin from a tab', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)
    const state = ctx.getRegisteredTabKinds()[0]!.open!('', 'agent:1') as AgentTabState

    state.openSettings()

    expect(services.ui.commands.getRuns()).toStrictEqual([
      {
        command: SETTINGS_OPEN_COMMAND,
        target: undefined,
        itemId: undefined,
        values: { plugin: PLUGIN_ID },
      },
    ])
  })

  it('opens another conversation each time the command runs', async () => {
    const strip = createWindow()
    const { ctx, services } = createParts(undefined, strip)
    strip.bind(ctx)
    activate(ctx, services)

    await ctx.triggerCommand('chat.open')
    await ctx.triggerCommand('chat.open', {
      path: 'One.md',
      title: 'One.md',
      type: 'note',
      isFolder: false,
      others: [],
      tab: '',
    })

    expect(strip.tabOpens).toStrictEqual([
      [AGENT, ''],
      [AGENT, 'One.md'],
    ])
    expect(strip.tabs).toHaveLength(2)
  })

  it('writes the path of the note into the composer of the conversation last in use', async () => {
    const strip = createWindow()
    const { ctx, services } = createParts(undefined, strip)
    strip.bind(ctx)
    activate(ctx, services)

    expect(ctx.getRegisteredCommands().map((one) => one.id)).toStrictEqual([
      'chat.open',
      'note.ask',
    ])
    await ctx.triggerCommand('chat.open')
    await ctx.triggerCommand('note.ask', {
      path: 'notes/Orchard.md',
      title: 'Orchard',
      type: 'note',
      isFolder: false,
      others: [],
      tab: '',
    })

    expect(strip.tabOpens).toStrictEqual([[AGENT, '']])
    const state = strip.tabs[0]!.state as AgentTabState
    expect(state.draft.userQuestion.value).toBe('notes/Orchard.md — ')
  })

  it('opens a conversation for a question about a note where none is open', async () => {
    const strip = createWindow()
    const { ctx, services } = createParts(undefined, strip)
    strip.bind(ctx)
    activate(ctx, services)

    await ctx.triggerCommand('note.ask', {
      path: 'notes/Orchard.md',
      title: 'Orchard',
      type: 'note',
      isFolder: false,
      others: [],
      tab: '',
    })

    expect(strip.tabs).toHaveLength(1)
    const state = strip.tabs[0]!.state as AgentTabState
    expect(state.draft.userQuestion.value).toBe('notes/Orchard.md — ')
  })

  it('holds the conversation view, the tab kind, its two commands and the watch of its agents, and nothing else', () => {
    const { ctx, services } = createParts()
    activate(ctx, services)

    expect(ctx.identity.subscriptions).toHaveLength(5)
  })

  it('refuses to activate in a window that offers no connections', () => {
    const { workspace, relations } = createHost()
    expect(() =>
      activate(
        createMockPluginContext({ pluginId: PLUGIN_ID }),
        createMockHostServices({ workspace, relations: relations as unknown as VaultRelations }),
      ),
    ).toThrow('an agent chat requires a window, its connections and the links of the vault')
  })

  it('activates through the default plugin lifecycle', async () => {
    const { ctx, services } = createParts()
    await plugin.activate(ctx, services)

    expect(ctx.getRegisteredTabKinds()[0]?.kind).toBe(AGENT)
  })
})
