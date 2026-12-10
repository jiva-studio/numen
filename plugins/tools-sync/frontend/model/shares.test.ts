import { effectScope } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { FolderSharesClient, ReceivedSharesClient, SharedFolder } from '../api/shares'
import { createSharesView } from './shares'
import { ReportedError } from '@numen/plugin-sdk'

const FOOD: SharedFolder = {
  vaultId: 'v1',
  folder: 'Food',
  state: 'active',
  readers: [
    { label: 'Phone', fingerprint: '1111 2222 3333 4444', state: 'active' },
    { label: 'Old tablet', fingerprint: '5555 6666 7777 8888', state: 'removed' },
  ],
}

const createClients = (shared: SharedFolder[] = [FOOD]) => {
  const given: FolderSharesClient = {
    listShares: vi.fn(() => Promise.resolve(shared)),
    removeReader: vi.fn(() => {
      shared[0] = { ...FOOD, readers: [] }
      return Promise.resolve()
    }),
    stopShare: vi.fn(() => {
      shared.length = 0
      return Promise.resolve()
    }),
  }
  const received: ReceivedSharesClient = {
    listReceived: vi.fn(() =>
      Promise.resolve([
        {
          vaultId: 'r1',
          name: 'Plans',
          ownerFingerprint: 'AAAA BBBB CCCC DDDD',
          state: 'ended' as const,
          lastSyncedAt: '',
        },
      ]),
    ),
    leaveShare: vi.fn(() => Promise.resolve()),
  }
  return { given, received, view: createSharesView({ given, received, refreshMs: 10_000 }) }
}

describe('the page of the shared folders', () => {
  it('starts empty with no error before loading', () => {
    const { view } = createClients()

    expect(view.gives).toStrictEqual([])
    expect(view.receives).toStrictEqual([])
    expect(view.error).toBe('')
    expect(view.loadFailure).toBeNull()
  })

  it('lists the folders shared by this identity with the devices that read them', async () => {
    const { view } = createClients()

    await view.load()

    expect(view.gives).toStrictEqual([
      {
        vaultId: 'v1',
        folder: 'Food',
        isCreating: false,
        devices: [{ fingerprint: '1111 2222 3333 4444', name: 'Device «Phone» (1111 2222 3333…)' }],
      },
    ])
  })

  it('lists the folders shared with this identity and how they stand', async () => {
    const { view } = createClients()

    await view.load()

    expect(view.receives).toStrictEqual([
      {
        vaultId: 'r1',
        name: 'Plans',
        ownerShort: 'AAAA BBBB CCCC…',
        stateLabel: 'Sharing of this folder has ended',
        tone: 'alarm',
      },
    ])
  })

  it('removes the access of a device and lists the folders again', async () => {
    const { given, view } = createClients()
    await view.load()

    await view.removeAccess(view.gives[0]!, view.gives[0]!.devices[0]!)

    expect(given.removeReader).toHaveBeenCalledWith({
      vaultId: 'v1',
      folder: 'Food',
      fingerprint: '1111 2222 3333 4444',
    })
    expect(view.gives[0]?.devices).toStrictEqual([])
  })

  it('stops sharing a folder and drops it from the list', async () => {
    const { given, view } = createClients()
    await view.load()

    await view.stopSharing(view.gives[0]!)

    expect(given.stopShare).toHaveBeenCalledWith({ vaultId: 'v1', folder: 'Food' })
    expect(view.gives).toStrictEqual([])
  })

  it('leaves a received folder only after the question is answered', async () => {
    const { received, view } = createClients()
    await view.load()

    view.askLeave(view.receives[0]!)
    expect(received.leaveShare).not.toHaveBeenCalled()
    await view.confirmLeave()

    expect(received.leaveShare).toHaveBeenCalledWith({ vaultId: 'r1' })
    expect(view.pendingLeave).toBeNull()
  })

  it('leaves nothing when the person cancels', async () => {
    const { received, view } = createClients()
    await view.load()

    view.askLeave(view.receives[0]!)
    view.cancelLeave()
    await view.confirmLeave()

    expect(received.leaveShare).not.toHaveBeenCalled()
    expect(view.error).toBe('')
  })

  it.each(['stopSharing', 'removeAccess'] as const)(
    'says the server is unreachable when %s fails with code unavailable',
    async (action) => {
      const { given, view } = createClients()
      await view.load()
      const failure = Object.assign(new ReportedError('down'), { code: 'unavailable' })
      vi.mocked(given.stopShare).mockRejectedValueOnce(failure)
      vi.mocked(given.removeReader).mockRejectedValueOnce(failure)

      if (action === 'stopSharing') await view.stopSharing(view.gives[0]!)
      else await view.removeAccess(view.gives[0]!, view.gives[0]!.devices[0]!)

      expect(view.error).toBe("Can't reach the sync server")
    },
  )

  it.each([
    ['requirement_unmet', 'noIdentity', 'No identity on this device'],
    ['unavailable', 'unreachable', "Can't reach the sync server"],
    ['internal', 'other', 'The vault index is damaged'],
  ])(
    'names the failure of code %s as %s, with no error text, and recovers on the next load',
    async (code, kind, text) => {
      const { given, view } = createClients()
      vi.mocked(given.listShares).mockRejectedValueOnce(
        Object.assign(new ReportedError('The vault index is damaged'), { code }),
      )

      await view.load()

      expect(view.loadFailure).toEqual({ kind, text })
      expect(view.error).toBe('')

      await view.load()

      expect(view.loadFailure).toBeNull()
    },
  )

  it('records action errors and clears them on a subsequent successful load', async () => {
    const { given, view } = createClients()
    await view.load()

    vi.mocked(given.stopShare).mockRejectedValueOnce(new ReportedError('cannot stop'))
    await view.stopSharing(view.gives[0]!)
    expect(view.error).toBe('cannot stop')

    await view.load()
    expect(view.error).toBe('')
  })

  it('polls again while a shared folder is creating, and stops when idle or scope is disposed', async () => {
    vi.useFakeTimers()
    try {
      const { given, received } = createClients([
        FOOD,
        { vaultId: 'v2', folder: 'Draft', state: 'creating', readers: [] },
      ])
      const scope = effectScope()
      const view = scope.run(() => createSharesView({ given, received, refreshMs: 500 }))!

      await view.load()
      expect(view.gives[1]?.isCreating).toBe(true)

      await vi.advanceTimersByTimeAsync(500)
      expect(vi.mocked(given.listShares).mock.calls.length).toBe(2)

      scope.stop()
      await vi.advanceTimersByTimeAsync(5000)
      expect(vi.mocked(given.listShares).mock.calls.length).toBe(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('polls again while a received share is receiving, and does not poll when all shares are settled', async () => {
    vi.useFakeTimers()
    try {
      const { given, received } = createClients([FOOD])
      vi.mocked(received.listReceived).mockResolvedValue([
        {
          vaultId: 'r1',
          name: 'Plans',
          ownerFingerprint: 'AAAA BBBB CCCC DDDD',
          state: 'ended',
          lastSyncedAt: '',
        },
        {
          vaultId: 'r2',
          name: 'Incoming',
          ownerFingerprint: '1111 2222 3333 4444',
          state: 'receiving',
          lastSyncedAt: '',
        },
      ])
      const view = createSharesView({ given, received, refreshMs: 500 })

      await view.load()
      await vi.advanceTimersByTimeAsync(500)
      expect(vi.mocked(received.listReceived).mock.calls.length).toBe(2)

      vi.mocked(received.listReceived).mockResolvedValue([
        {
          vaultId: 'r1',
          name: 'Plans',
          ownerFingerprint: 'AAAA BBBB CCCC DDDD',
          state: 'ready',
          lastSyncedAt: '',
        },
      ])
      await vi.advanceTimersByTimeAsync(500)
      const settledCalls = vi.mocked(received.listReceived).mock.calls.length
      await vi.advanceTimersByTimeAsync(5000)
      expect(vi.mocked(received.listReceived).mock.calls.length).toBe(settledCalls)
      view.stop()
    } finally {
      vi.useRealTimers()
    }
  })

  it('reads the folders again after a failed read, waiting longer after each failure', async () => {
    vi.useFakeTimers()
    try {
      const { given, received } = createClients([
        { vaultId: 'v2', folder: 'Draft', state: 'creating', readers: [] },
      ])
      const view = createSharesView({ given, received, refreshMs: 500 })
      await view.load()
      vi.mocked(given.listShares).mockRejectedValue(new Error('the plugin did not answer'))

      await vi.advanceTimersByTimeAsync(500)
      await vi.advanceTimersByTimeAsync(1000)
      expect(vi.mocked(given.listShares).mock.calls.length).toBe(3)
      await vi.advanceTimersByTimeAsync(1999)
      expect(vi.mocked(given.listShares).mock.calls.length).toBe(3)

      vi.mocked(given.listShares).mockResolvedValue([FOOD])
      await vi.advanceTimersByTimeAsync(1)
      expect(view.loadFailure).toBeNull()
      expect(view.gives[0]?.folder).toBe('Food')
      view.stop()
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('the page of the shared folders while a read is late', () => {
  it('keeps the removed device out when a read from before the removal answers last', async () => {
    const { given, view } = createClients()
    await view.load()
    let answerOld = (): void => undefined
    vi.mocked(given.listShares).mockImplementationOnce(
      () => new Promise((resolve) => (answerOld = () => resolve([FOOD]))),
    )
    const old = view.load()

    await view.removeAccess(view.gives[0]!, view.gives[0]!.devices[0]!)
    answerOld()
    await old

    expect(view.gives[0]?.devices).toStrictEqual([])
  })
})

describe('a reader removed twice before the server answers', () => {
  it('asks the server once', async () => {
    const { given, view } = createClients()
    await view.load()
    let answer: () => void = () => undefined
    vi.mocked(given.removeReader).mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          answer = resolve
        }),
    )
    const row = view.gives[0]!
    const device = row.devices[0]!

    const first = view.removeAccess(row, device)
    const second = view.removeAccess(row, device)
    answer()
    await Promise.all([first, second])

    expect(given.removeReader).toHaveBeenCalledTimes(1)
  })
})
