/**
 * The history a plugin reads and restores: listing needs `history:read`, restoring a change and
 * undoing a run need `history:write`.
 */
import { describe, expect, it, vi } from 'vitest'
import { HISTORY_SOURCE, WIRE_ERROR_CODE, type HistoryClient } from '@numen/core-client'
import { createPluginParts } from './context'
import { createPluginHistory } from '../pluginHistory'
import { createTestContextHost } from '../testing/contextHost'

const PLUGIN = 'md.numen.tools.history'

type Answer<M extends keyof HistoryClient> = Awaited<ReturnType<HistoryClient[M]>>

const LISTED: Partial<Answer<'listChanges'>> = {
  error: WIRE_ERROR_CODE.UNSPECIFIED,
  changes: [
    {
      $typeName: 'numen.v1.HistoryChange',
      id: 7n,
      timeUnixMs: 1_776_000_000_000n,
      kind: 'write',
      path: 'Garden/Tomatoes.md',
      pathBefore: '',
      caller: 'md.numen.agents.tools.vault',
      callerName: 'Vault tools',
      changeSet: '01JRUNTOMATO00000000000000',
      revertsChangeSet: '',
      isReverted: false,
    },
  ],
}
const REFUSED: Partial<Answer<'restoreChange'>> = { error: WIRE_ERROR_CODE.CHANGED }
const UNDONE: Partial<Answer<'undoChangeSet'>> = {
  error: WIRE_ERROR_CODE.UNSPECIFIED,
  undone: ['Garden/Tomatoes.md'],
  kept: [],
}

const REVISED = { revision: 1n }

const createContext = (permissions: readonly string[]) => {
  const client: HistoryClient = {
    listChanges: vi.fn(async () => LISTED as Answer<'listChanges'>),
    watchChanges: vi.fn(async function* () {
      yield REVISED as never
    }),
    restoreChange: vi.fn(async () => REFUSED as Answer<'restoreChange'>),
    undoChangeSet: vi.fn(async () => UNDONE as Answer<'undoChangeSet'>),
  }
  const host = createTestContextHost({ vault: { getHistory: () => createPluginHistory(client) } })
  const context = createPluginParts(PLUGIN, host, {
    id: PLUGIN,
    name: 'History',
    version: '1.0.0',
    permissions,
  })
  return { context, client }
}

describe('the history of a plugin', () => {
  it('lists the changes of a vault with history:read', async () => {
    const { context, client } = createContext(['history:read'])

    const answer = await context.host.history!.listChanges({
      vaultId: 'garden',
      source: 'agent',
      path: 'tomato',
    })

    expect(answer).toStrictEqual({
      ok: true,
      value: [
        {
          id: 7,
          time: 1_776_000_000_000,
          kind: 'write',
          path: 'Garden/Tomatoes.md',
          pathBefore: '',
          caller: 'md.numen.agents.tools.vault',
          callerName: 'Vault tools',
          changeSet: '01JRUNTOMATO00000000000000',
          revertsChangeSet: '',
          isReverted: false,
        },
      ],
    })
    expect(client.listChanges).toHaveBeenCalledWith({
      vaultId: 'garden',
      before: 0n,
      limit: 0,
      path: 'tomato',
      source: HISTORY_SOURCE.AGENT,
      caller: '',
    })
  })

  it('answers permissionDenied without history:read and does not ask the core', async () => {
    const { context, client } = createContext(['vault:read'])

    const answer = await context.host.history!.listChanges({ vaultId: 'garden' })

    expect(answer).toStrictEqual({
      ok: false,
      error: {
        error: 'permissionDenied',
        message: `Plugin "${PLUGIN}" lacks required permission "history:read" for history.listChanges`,
      },
    })
    expect(client.listChanges).not.toHaveBeenCalled()
  })

  it('calls the watcher of a vault with history:read', async () => {
    const { context, client } = createContext(['history:read'])
    const handler = vi.fn()

    const watching = context.host.history!.watchChanges('garden', handler)
    await vi.waitFor(() => expect(handler).toHaveBeenCalledOnce())
    watching.dispose()

    expect(client.watchChanges).toHaveBeenCalledWith(
      { vaultId: 'garden' },
      { signal: expect.any(AbortSignal) },
    )
  })

  it('refuses a watch without history:read and does not ask the core', () => {
    const { context, client } = createContext([])

    expect(() => context.host.history!.watchChanges('garden', vi.fn())).toThrow('history:read')
    expect(client.watchChanges).not.toHaveBeenCalled()
  })

  it('refuses to restore a change or undo a run with history:read alone', async () => {
    const { context, client } = createContext(['history:read'])

    const restored = await context.host.history!.restoreChange('garden', 7)
    const undone = await context.host.history!.undoChangeSet('garden', '01JRUNTOMATO00000000000000')

    expect(restored.ok || restored.error.error).toBe('permissionDenied')
    expect(undone.ok || undone.error.error).toBe('permissionDenied')
    expect(client.restoreChange).not.toHaveBeenCalled()
    expect(client.undoChangeSet).not.toHaveBeenCalled()
  })

  it('answers why a change was not restored, and what an undo of a run did, with history:write', async () => {
    const { context } = createContext(['history:write'])

    const restored = await context.host.history!.restoreChange('garden', 7)
    const undone = await context.host.history!.undoChangeSet('garden', '01JRUNTOMATO00000000000000')

    expect(restored.ok || restored.error.error).toBe('changedSince')
    expect(undone).toStrictEqual({ ok: true, value: { undone: ['Garden/Tomatoes.md'], kept: [] } })
  })

  it('is left out where the window has no history', () => {
    const context = createPluginParts(PLUGIN, createTestContextHost({}), {
      permissions: ['history:read'],
    })

    expect(context.host.history).toBeUndefined()
  })
})
