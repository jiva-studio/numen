/** The session of a link reads the link the core holds and passes the answers of the person on, against the real store. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { runInBackground } from '@numen/ui'
import { createIdentityStore, type LinkRole } from '@/entities/identity'
import {
  createIdentityClient,
  createLinkInfo,
  type IdentityCalls,
  wrapIdentityClient,
} from '@/testing/identityClient'
import { createLinkSession } from './createLinkSession'

const openSession = (overrides: Partial<IdentityCalls>, role: LinkRole = 'joiner') => {
  const store = createIdentityStore(wrapIdentityClient(createIdentityClient(overrides)), vi.fn())
  const session = createLinkSession(() => store.devices.link, role)
  session.lifetime.open()
  return { session, answers: session.answers }
}

const ok = <T>(value: T) => Promise.resolve({ ok: true as const, value })

describe('createLinkSession', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('has no link before a mode is chosen', () => {
    const { session } = openSession({})
    expect(session.link.value).toBeUndefined()
  })

  it('starts to show the QR code of a host when it opens', async () => {
    const startLink = vi.fn(() => ok(createLinkInfo()))
    openSession({ startLink }, 'host')
    await vi.advanceTimersByTimeAsync(0)
    expect(startLink).toHaveBeenCalledWith('host', 'show', '')
  })

  it('reports a link that waits 15 seconds for its channel as stalled and cancels it', async () => {
    const waiting = createLinkInfo({ phase: 'waitingForChannel', qrText: '' })
    const cancelLink = vi.fn(() => ok(undefined))
    const { session } = openSession({
      startLink: () => ok(waiting),
      getLink: () => ok(waiting),
      cancelLink,
    })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(14000)
    expect(session.isStalled.value).toBe(false)
    await vi.advanceTimersByTimeAsync(1500)
    expect(session.isStalled.value).toBe(true)
    expect(cancelLink).toHaveBeenCalledOnce()
  })

  it('starts the same link again on retry', async () => {
    const startLink = vi.fn(() => ok(createLinkInfo()))
    const { session } = openSession({ startLink, getLink: () => ok(createLinkInfo()) })
    await session.start('scan', 'numen://x')
    await session.retry()
    expect(startLink).toHaveBeenCalledTimes(2)
    expect(startLink).toHaveBeenLastCalledWith('joiner', 'scan', 'numen://x')
  })

  it('waits for the stalled link to be cancelled once before retrying', async () => {
    const waiting = createLinkInfo({ phase: 'waitingForChannel', qrText: '' })
    let release: () => void = () => undefined
    const cancelled = new Promise<void>((resolve) => {
      release = resolve
    })
    const cancelLink = vi.fn(async () => {
      await cancelled
      return ok(undefined)
    })
    const startLink = vi.fn(() => ok(waiting))
    const { session } = openSession({ startLink, getLink: () => ok(waiting), cancelLink })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(15_000)
    const retry = session.retry()
    await vi.advanceTimersByTimeAsync(0)
    expect(cancelLink).toHaveBeenCalledOnce()
    expect(startLink).toHaveBeenCalledOnce()
    release()
    await retry
    expect(startLink).toHaveBeenCalledTimes(2)
    expect(session.isStalled.value).toBe(false)
  })

  it('starts a link and reads it again every half second until it ends', async () => {
    const getLink = vi.fn(() => ok(createLinkInfo()))
    const { session } = openSession({ startLink: () => ok(createLinkInfo()), getLink })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(1500)
    expect(getLink).toHaveBeenCalledTimes(3)
    expect(session.link.value?.qrText).toBe(createLinkInfo().qrText)
  })

  it('stops reading once the link failed', async () => {
    const failed = createLinkInfo({ phase: 'failed', reason: 'declined' })
    const getLink = vi.fn(() => ok(failed))
    const { session } = openSession({ startLink: () => ok(createLinkInfo()), getLink })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(2000)
    expect(getLink).toHaveBeenCalledTimes(1)
  })

  it('shows the refusal of a start and holds no link', async () => {
    const { session } = openSession({
      startLink: () =>
        Promise.resolve({ ok: false, error: { error: 'linkTextInvalid', message: 'x' } }),
    })
    await session.start('scan', 'x')
    expect(session.problem.value).toBe('This text is not the link of a QR code.')
  })

  it('cancels an active link when the dialog closes', async () => {
    const cancelLink = vi.fn(() => ok(undefined))
    const { session } = openSession({
      startLink: () => ok(createLinkInfo()),
      getLink: () => ok(createLinkInfo()),
      cancelLink,
    })
    await session.start('show')
    session.lifetime.dispose()
    await vi.advanceTimersByTimeAsync(0)
    expect(cancelLink).toHaveBeenCalledOnce()
  })

  it('passes the answer of the person on and reads the link again', async () => {
    const decideLink = vi.fn(() => ok(undefined))
    const getLink = vi.fn(() => ok(createLinkInfo({ phase: 'confirmPeer' })))
    const { session, answers } = openSession({
      startLink: () => ok(createLinkInfo()),
      getLink,
      decideLink,
    })
    await session.start('show')
    await answers.decide(true)
    expect(decideLink).toHaveBeenCalledWith(true)
    expect(getLink).toHaveBeenCalled()
  })
  it('leaves no timer and cancels the link when the dialog closes while the link starts', async () => {
    let finish: (value: ReturnType<typeof createLinkInfo>) => void = () => undefined
    const cancelLink = vi.fn(() => ok(undefined))
    const getLink = vi.fn(() => ok(createLinkInfo()))
    const { session } = openSession({
      startLink: () =>
        new Promise((resolve) => (finish = (value) => resolve({ ok: true as const, value }))),
      getLink,
      cancelLink,
    })
    const starting = session.start('show')
    await vi.advanceTimersByTimeAsync(0)
    session.lifetime.dispose()
    finish(createLinkInfo())
    await starting
    await vi.advanceTimersByTimeAsync(2000)
    expect(getLink).not.toHaveBeenCalled()
    expect(cancelLink).toHaveBeenCalled()
  })

  it('reads nothing after the dialog closes while an answer is pending', async () => {
    let finish: () => void = () => undefined
    const getLink = vi.fn(() => ok(createLinkInfo()))
    const { session, answers } = openSession({
      startLink: () => ok(createLinkInfo()),
      getLink,
      decideLink: () =>
        new Promise((resolve) => (finish = () => resolve({ ok: true as const, value: undefined }))),
    })
    await session.start('show')
    getLink.mockClear()
    const asking = answers.decide(true)
    session.lifetime.dispose()
    finish()
    await asking
    expect(getLink).not.toHaveBeenCalled()
  })

  it('does not stay busy when a call throws', async () => {
    const { session } = openSession({
      startLink: () => Promise.reject(new Error('down')),
    })
    await session.start('show').catch(() => undefined)
    expect(session.isBusy.value).toBe(false)
  })

  it('does not stay busy when an answer throws', async () => {
    const { session, answers } = openSession({
      startLink: () => ok(createLinkInfo()),
      getLink: () => ok(createLinkInfo()),
      decideLink: () => Promise.reject(new Error('down')),
    })
    await session.start('show')
    await answers.decide(true).catch(() => undefined)
    expect(session.isBusy.value).toBe(false)
  })

  it('keeps one timer when it starts twice', async () => {
    const getLink = vi.fn(() => ok(createLinkInfo()))
    const { session } = openSession({ startLink: () => ok(createLinkInfo()), getLink })
    await Promise.all([session.start('show'), session.start('show')])
    await vi.advanceTimersByTimeAsync(1000)
    expect(getLink).toHaveBeenCalledTimes(2)
  })

  it('drops an answer to an older read when a newer one came', async () => {
    const resolvers: Array<(info: ReturnType<typeof createLinkInfo>) => void> = []
    const getLink = vi.fn(
      () =>
        new Promise<{ ok: true; value: ReturnType<typeof createLinkInfo> }>((resolve) =>
          resolvers.push((value) => resolve({ ok: true as const, value })),
        ),
    )
    const { session } = openSession({ startLink: () => ok(createLinkInfo()), getLink })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(500)
    runInBackground(session.answers.decide(true), () => undefined)
    await vi.advanceTimersByTimeAsync(0)
    expect(resolvers).toHaveLength(2)
    resolvers[1]?.(createLinkInfo({ phase: 'confirmPeer' }))
    await vi.advanceTimersByTimeAsync(0)
    resolvers[0]?.(createLinkInfo({ phase: 'waitingForChannel' }))
    await vi.advanceTimersByTimeAsync(0)
    expect(session.link.value?.phase).toBe('confirmPeer')
  })

  it('reports the link as stalled and stops reading after the reads keep failing', async () => {
    const getLink = vi.fn(() => Promise.reject<never>(new Error('down')))
    const { session } = openSession({ startLink: () => ok(createLinkInfo()), getLink })
    await session.start('show')
    await vi.advanceTimersByTimeAsync(10_000)
    expect(session.isStalled.value).toBe(true)
    const reads = getLink.mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(getLink.mock.calls.length).toBe(reads)
  })
})
