import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure, asValue, type Result } from '@numen/result'
import { createLinkPoll } from './createLinkPoll'
import type { LinkInfo } from './identity'

type Link = Pick<LinkInfo, 'phase'>
const waiting: Link = { phase: 'waitingForChannel' }
const ready: Link = { phase: 'waitingForPeer' }
const start = async () => asValue(waiting)

function createPoll() {
  const read = vi.fn<() => Promise<Result<Link, string>>>(async () => asValue(waiting))
  const cancel = vi.fn(async () => asValue(undefined))
  const onInfo = vi.fn()
  const onStalled = vi.fn()
  const onStartError = vi.fn()
  const poll = createLinkPoll({ read, cancel, onInfo, onStalled, onStartError })
  return { poll, read, cancel, onInfo, onStalled, onStartError }
}

function createPendingRead() {
  let resolve: (answer: Result<Link, string>) => void = () => undefined
  const answer = new Promise<Result<Link, string>>((done) => {
    resolve = done
  })
  return { answer, resolve }
}

describe('createLinkPoll', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('waits half a second after a read finishes before starting the next one', async () => {
    const { poll, read } = createPoll()
    const pending = createPendingRead()
    read.mockReturnValueOnce(pending.answer)
    await poll.start(start)
    await vi.advanceTimersByTimeAsync(499)
    expect(read).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(5000)
    expect(read).toHaveBeenCalledOnce()
    pending.resolve(asValue(ready))
    await vi.advanceTimersByTimeAsync(499)
    expect(read).toHaveBeenCalledOnce()
    await vi.advanceTimersByTimeAsync(1)
    expect(read).toHaveBeenCalledTimes(2)
    await poll.stop()
  })

  it('cancels once on the thirtieth successful wait for the channel', async () => {
    const { poll, read, cancel, onStalled } = createPoll()
    read.mockResolvedValueOnce(asFailure('offline'))
    await poll.start(start)
    await vi.advanceTimersByTimeAsync(15_000)
    expect(cancel).not.toHaveBeenCalled()
    expect(onStalled).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(500)
    expect(cancel).toHaveBeenCalledOnce()
    expect(onStalled).toHaveBeenCalledOnce()
    await poll.stop()
    await vi.advanceTimersByTimeAsync(5000)
    expect(cancel).toHaveBeenCalledOnce()
    expect(read).toHaveBeenCalledTimes(31)
  })

  it('starts counting channel waits again after another phase', async () => {
    const { poll, read, cancel } = createPoll()
    await poll.start(start)
    await vi.advanceTimersByTimeAsync(14_500)
    read.mockResolvedValueOnce(asValue(ready))
    await vi.advanceTimersByTimeAsync(15_000)
    expect(cancel).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(500)
    expect(cancel).toHaveBeenCalledOnce()
  })

  it('resets failed reads on success and reports the sixth consecutive failure', async () => {
    const { poll, read, cancel, onStalled } = createPoll()
    read.mockResolvedValue(asFailure('offline'))
    await poll.start(start)
    await vi.advanceTimersByTimeAsync(2500)
    read.mockResolvedValueOnce(asValue(ready)).mockRejectedValueOnce(new Error('lost connection'))
    await vi.advanceTimersByTimeAsync(3000)
    expect(onStalled).not.toHaveBeenCalled()
    expect(cancel).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(500)
    expect(onStalled).toHaveBeenCalledWith('offline')
    expect(cancel).toHaveBeenCalledOnce()
    await vi.advanceTimersByTimeAsync(5000)
    expect(read).toHaveBeenCalledTimes(12)
    expect(cancel).toHaveBeenCalledOnce()
  })

  it.each(['linked', 'failed'] as const)(
    'publishes %s and stops without cancelling',
    async (phase) => {
      const { poll, read, cancel, onInfo } = createPoll()
      read.mockResolvedValue(asValue({ phase }))
      await poll.start(start)
      await vi.advanceTimersByTimeAsync(3000)
      await poll.stop()
      expect(onInfo).toHaveBeenLastCalledWith({ phase })
      expect(read).toHaveBeenCalledOnce()
      expect(cancel).not.toHaveBeenCalled()
    },
  )

  it('does not read a link that failed to start', async () => {
    const { poll, read, cancel, onStartError } = createPoll()
    await poll.start(async () => asFailure('invalid code'))
    await vi.advanceTimersByTimeAsync(500)
    expect(onStartError).toHaveBeenCalledWith('invalid code')
    expect(read).not.toHaveBeenCalled()
    expect(cancel).not.toHaveBeenCalled()
  })

  it.each([asValue(waiting), asFailure('offline')])(
    'ignores an older answer %j after a newer read',
    async (answer) => {
      const { poll, read, onInfo, onStalled } = createPoll()
      const pending = createPendingRead()
      read.mockReturnValueOnce(pending.answer).mockResolvedValueOnce(asValue(ready))
      await poll.start(start)
      await vi.advanceTimersByTimeAsync(500)
      await poll.readOnce()
      pending.resolve(answer)
      await vi.advanceTimersByTimeAsync(0)
      expect(onInfo).toHaveBeenLastCalledWith(ready)
      read.mockResolvedValue(asFailure('offline'))
      await vi.advanceTimersByTimeAsync(2500)
      expect(onStalled).not.toHaveBeenCalled()
      await poll.stop()
    },
  )

  it.each([asValue(ready), asFailure('offline')])(
    'ignores a pending read %j after a restart',
    async (answer) => {
      const { poll, read, cancel, onInfo, onStalled } = createPoll()
      const pending = createPendingRead()
      read.mockReturnValueOnce(pending.answer)
      await poll.start(start)
      await vi.advanceTimersByTimeAsync(500)
      await poll.start(start)
      pending.resolve(answer)
      await vi.advanceTimersByTimeAsync(0)
      expect(onInfo).toHaveBeenCalledTimes(2)
      expect(cancel).toHaveBeenCalledOnce()
      expect(onStalled).not.toHaveBeenCalled()
      await poll.stop()
    },
  )

  it('cancels a late start before allowing the next request', async () => {
    const { poll, cancel, onInfo } = createPoll()
    const pending = createPendingRead()
    const first = poll.start(() => pending.answer)
    await vi.advanceTimersByTimeAsync(0)
    const next = vi.fn(start)
    const retry = poll.start(next)
    expect(next).not.toHaveBeenCalled()
    pending.resolve(asValue(ready))
    await first
    await retry
    expect(cancel).toHaveBeenCalledOnce()
    expect(onInfo).toHaveBeenCalledOnce()
    expect(onInfo).toHaveBeenCalledWith(waiting)
    await poll.stop()
  })
})
