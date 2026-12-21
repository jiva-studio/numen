import { effectScope } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import type { ShareInvitationClient, ShareRequest } from '../api/invitations'
import type { FolderSharesClient, SharedFolder } from '../api/shares'
import { createInvitationView } from './invitation'
import { ReportedError } from '@numen/plugin-sdk'

const TARGET = { vaultId: 'v1', folder: 'Food' }
const PHONE = { label: 'Phone', fingerprint: '1111 2222', state: 'active' } as const
const REQUEST: ShareRequest = {
  requestId: 'r1',
  ...TARGET,
  deviceName: 'Phone',
  fingerprint: '1111 2222',
  code: '482913',
}

interface World {
  alive: boolean
  requests: ShareRequest[]
  shared: SharedFolder[]
}

const createWorld = (): {
  world: World
  invitations: ShareInvitationClient
  shares: FolderSharesClient
} => {
  const world: World = { alive: true, requests: [], shared: [] }
  return {
    world,
    invitations: {
      startShareInvitation: vi.fn(() =>
        Promise.resolve({ id: 'i1', link: 'numen-share:abc', expiresAt: '2026-11-25T12:00:00Z' }),
      ),
      listShareInvitations: vi.fn(() =>
        Promise.resolve(
          world.alive
            ? [{ id: 'i1', folder: 'Food', expiresAt: '2026-11-25T12:00:00Z', isRequested: false }]
            : [],
        ),
      ),
      revokeShareInvitation: vi.fn(() => {
        world.alive = false
        return Promise.resolve()
      }),
      listShareRequests: vi.fn(() => Promise.resolve(world.requests)),
      approveShareRequest: vi.fn(() => {
        world.alive = false
        world.requests = []
        world.shared = [{ ...TARGET, state: 'active', readers: [PHONE] }]
        return Promise.resolve()
      }),
      declineShareRequest: vi.fn(() => {
        world.requests = []
        return Promise.resolve()
      }),
    },
    shares: {
      listShares: vi.fn(() => Promise.resolve(world.shared)),
      removeReader: vi.fn(() => {
        world.shared = [{ ...TARGET, state: 'active', readers: [{ ...PHONE, state: 'removed' }] }]
        return Promise.resolve()
      }),
      stopShare: vi.fn(() => Promise.resolve()),
    },
  }
}

const create = (refreshMs = 10_000, writeClipboard?: (text: string) => Promise<void>) => {
  const { world, invitations, shares } = createWorld()
  const close = vi.fn()
  const view = createInvitationView({
    invitations,
    shares,
    target: TARGET,
    close,
    refreshMs,
    now: () => new Date('2026-11-25T11:50:00Z'),
    ...(writeClipboard ? { writeClipboard } : {}),
  })
  return { world, invitations, shares, view, close }
}

describe('the dialog of a folder shared by a link', () => {
  it('starts with empty defaults before start is called', async () => {
    const { invitations, view } = create()

    expect([view.link, view.expiresAt, view.isStarting, view.people, view.error]).toStrictEqual([
      '',
      '',
      true,
      [],
      '',
    ])

    await view.revoke()
    expect(invitations.revokeShareInvitation).toHaveBeenCalledWith('')
  })

  it('derives the display name from the last folder segment or falls back to vaultName', () => {
    const { invitations, shares } = createWorld()
    const base = { invitations, shares, close: vi.fn(), now: () => new Date() }

    expect(
      createInvitationView({ ...base, target: { vaultId: 'v1', folder: 'Notes/Recipes/Food' } })
        .name,
    ).toBe('Food')
    expect(
      createInvitationView({ ...base, target: { vaultId: 'v1', folder: '' }, vaultName: 'Work' })
        .name,
    ).toBe('Work')
    expect(createInvitationView({ ...base, target: { vaultId: 'v1', folder: '' } }).name).toBe('')
  })

  it('has the link and its expiry once it is started, and waits for a device', async () => {
    const { view } = create()

    await view.start()

    expect([
      view.link,
      view.expiresAt,
      view.isStarting,
      view.isLinkAlive,
      view.request,
      view.people,
      view.error,
    ]).toStrictEqual(['numen-share:abc', '2026-11-25T12:00:00Z', false, true, undefined, [], ''])
    view.stop()
  })

  it('shows the request of a device for this folder only', async () => {
    const { world, view } = create()
    world.requests = [
      { ...REQUEST, requestId: 'r-other-vault', vaultId: 'v2' },
      { ...REQUEST, requestId: 'r-other-folder', folder: 'Drinks' },
      REQUEST,
    ]

    await view.start()

    expect(view.request?.requestId).toBe('r1')
    view.stop()
  })

  it('ignores invitations for other ids and requests for other vaults', async () => {
    const { world, invitations, view } = create()
    vi.mocked(invitations.listShareInvitations).mockResolvedValue([
      { id: 'other', folder: 'Food', expiresAt: '2026-11-25T12:00:00Z', isRequested: false },
    ])
    world.requests = [{ ...REQUEST, requestId: 'r-other-vault', vaultId: 'v2' }]

    await view.start()

    expect(view.isLinkAlive).toBe(false)
    expect(view.request).toBeUndefined()
  })

  it('lists the device as a reader once it is allowed, and the link is used up', async () => {
    const { world, invitations, view } = create()
    world.requests = [REQUEST]
    await view.start()

    await view.approve()

    expect(invitations.approveShareRequest).toHaveBeenCalledWith('r1', REQUEST.fingerprint)
    expect(view.request).toBeUndefined()
    expect(view.isLinkAlive).toBe(false)
    expect(view.people).toStrictEqual([{ deviceName: 'Phone', fingerprint: '1111 2222' }])
  })

  it('has no reader after the device is declined', async () => {
    const { world, invitations, view } = create()
    world.requests = [REQUEST]
    await view.start()

    await view.decline()

    expect(invitations.declineShareRequest).toHaveBeenCalledWith('r1')
    expect(view.request).toBeUndefined()
    expect(view.people).toStrictEqual([])
    view.stop()
  })

  it('stops the link when it is revoked', async () => {
    const { invitations, view } = create()
    await view.start()

    await view.revoke()

    expect(invitations.revokeShareInvitation).toHaveBeenCalledWith('i1')
    expect(view.isLinkAlive).toBe(false)
  })

  it('removes the access of a device and drops it from the list', async () => {
    const { world, shares, view } = create()
    world.requests = [REQUEST]
    await view.start()
    await view.approve()

    await view.removeAccess(view.people[0] as never)

    expect(shares.removeReader).toHaveBeenCalledWith({ ...TARGET, fingerprint: '1111 2222' })
    expect(view.people).toStrictEqual([])
  })

  it('keeps the words of a failure to start the link', async () => {
    const { invitations, view } = create()
    vi.mocked(invitations.startShareInvitation).mockRejectedValue(new ReportedError('No identity'))

    await view.start()

    expect([view.error, view.isStarting, view.isLinkAlive]).toStrictEqual([
      'No identity',
      false,
      false,
    ])
  })

  it('asks again while the link works, and no more once it is stopped', async () => {
    vi.useFakeTimers()
    const { invitations, shares, view } = create(1000)
    await view.start()

    await vi.advanceTimersByTimeAsync(2000)
    expect(vi.mocked(invitations.listShareInvitations).mock.calls.length).toBeGreaterThan(2)
    view.stop()
    const asked = vi.mocked(shares.listShares).mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)

    expect(vi.mocked(shares.listShares).mock.calls.length).toBe(asked)
    vi.useRealTimers()
  })

  it('stops asking after the asks keep failing', async () => {
    vi.useFakeTimers()
    const { invitations, view } = create(1000)
    await view.start()
    vi.mocked(invitations.listShareInvitations).mockRejectedValue(new ReportedError('No identity'))

    await vi.advanceTimersByTimeAsync(30_000)
    const asked = vi.mocked(invitations.listShareInvitations).mock.calls.length
    await vi.advanceTimersByTimeAsync(30_000)

    expect(vi.mocked(invitations.listShareInvitations).mock.calls.length).toBe(asked)
    expect(asked).toBeLessThanOrEqual(10)
    vi.useRealTimers()
  })

  it('keeps polling while a request is pending even if the link is gone, and stops when both are gone', async () => {
    vi.useFakeTimers()
    const { world, invitations, view } = create(1000)
    world.alive = false
    world.requests = [REQUEST]
    await view.start()

    const before = vi.mocked(invitations.listShareInvitations).mock.calls.length
    await vi.advanceTimersByTimeAsync(1000)
    expect(vi.mocked(invitations.listShareInvitations).mock.calls.length).toBe(before + 1)

    world.requests = []
    await vi.advanceTimersByTimeAsync(1000)
    const afterDone = vi.mocked(invitations.listShareInvitations).mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(vi.mocked(invitations.listShareInvitations).mock.calls.length).toBe(afterDone)
    vi.useRealTimers()
  })

  it('records refresh errors, retries on transient failures, and clears error and failure streak on recovery', async () => {
    vi.useFakeTimers()
    const { invitations, view } = create(1000)
    await view.start()

    const listMock = vi.mocked(invitations.listShareInvitations)
    listMock
      .mockRejectedValueOnce(new ReportedError('blip 1'))
      .mockRejectedValueOnce(new ReportedError('blip 2'))
      .mockRejectedValueOnce(new ReportedError('blip 3'))
      .mockResolvedValueOnce([
        { id: 'i1', folder: 'Food', expiresAt: '2026-11-25T12:00:00Z', isRequested: false },
      ])
      .mockRejectedValueOnce(new ReportedError('blip 4'))
      .mockRejectedValueOnce(new ReportedError('blip 5'))
      .mockRejectedValueOnce(new ReportedError('blip 6'))

    await vi.advanceTimersByTimeAsync(1000)
    expect(view.error).toBe('blip 1')

    await vi.advanceTimersByTimeAsync(3000)
    expect(view.error).toBe('')

    await vi.advanceTimersByTimeAsync(4000)
    expect(view.error).toBe('')
    expect(listMock.mock.calls.length).toBeGreaterThanOrEqual(8)
    view.stop()
    vi.useRealTimers()
  })

  it('stops polling when its Vue effect scope is disposed', async () => {
    vi.useFakeTimers()
    const scope = effectScope()
    const { invitations, view } = scope.run(() => create(1000))!
    await view.start()

    scope.stop()
    const asked = vi.mocked(invitations.listShareInvitations).mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(vi.mocked(invitations.listShareInvitations).mock.calls.length).toBe(asked)
    vi.useRealTimers()
  })

  it('tracks isBusy during an action, records action errors, and ignores approve/decline with no request', async () => {
    const { invitations, view } = create()
    await view.start()

    await view.approve()
    await view.decline()
    expect(invitations.approveShareRequest).not.toHaveBeenCalled()
    expect(invitations.declineShareRequest).not.toHaveBeenCalled()
    expect(view.error).toBe('')

    let finish!: () => void
    vi.mocked(invitations.revokeShareInvitation).mockImplementationOnce(
      () => new Promise<void>((resolve) => (finish = resolve)),
    )
    const pending = view.revoke()
    expect(view.isBusy).toBe(true)
    finish()
    await pending
    expect(view.isBusy).toBe(false)

    vi.mocked(invitations.revokeShareInvitation).mockRejectedValueOnce(
      new ReportedError('cannot revoke'),
    )
    await view.revoke()
    expect(view.error).toBe('cannot revoke')
    expect(view.isBusy).toBe(false)
    view.stop()
  })

  it('formats time left and copies the link to the clipboard', async () => {
    const writeText = vi.fn(() => Promise.resolve())
    const { view } = create(10_000, writeText)
    try {
      await view.start()

      expect(view.getTimeLeft()).toBe('10 min')
      await view.copyLink()
      expect(writeText).toHaveBeenCalledWith('numen-share:abc')
    } finally {
      view.stop()
    }
  })
})
