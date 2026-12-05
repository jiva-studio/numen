import { describe, expect, it } from 'vitest'
import { ReportedError, type Result } from '@numen/result'
import { createMessageLog } from '@/shared/model/notices/messages'
import { createRemoteCalls } from './createRemoteCalls'

interface Refusal {
  readonly code: string
}

const WORDS = {
  loadFailed: 'The things could not be read.',
  describeFailure: (failure: Refusal): string => `Refused: ${failure.code}`,
}

const setup = () => {
  const log = createMessageLog()
  const remote = createRemoteCalls<Refusal>(WORDS, log.getWriter('things'))
  const shown = (): string | undefined => log.messages.value[0]?.text
  return { remote, shown, log }
}

const defer = <T>() => {
  let resolve: (value: T) => void = () => undefined
  const promise = new Promise<T>((done) => {
    resolve = done
  })
  return { promise, resolve }
}

describe('a read', () => {
  it('applies the value, answers it and takes a failure message away', async () => {
    const { remote, shown, log } = setup()
    log.getWriter('things')('The things could not be read. stale', 'error')
    let held = 0

    const answer = await remote.load(
      () => Promise.resolve(7),
      (value) => {
        held = value
      },
    )

    expect(answer).toBe(7)
    expect(held).toBe(7)
    expect(shown()).toBeUndefined()
  })

  it('writes the words and the reason of a failure as an error, and applies nothing', async () => {
    const { remote, log } = setup()
    let held = 0

    const answer = await remote.load(
      () => Promise.reject(new ReportedError('the core is closing')),
      (value: number) => {
        held = value
      },
    )

    expect(answer).toBeUndefined()
    expect(held).toBe(0)
    expect(log.messages.value[0]).toMatchObject({
      severity: 'error',
      text: 'The things could not be read. the core is closing',
    })
  })

  it('drops the answer of a read that another read followed', async () => {
    const { remote } = setup()
    const first = defer<number>()
    const held: number[] = []
    const apply = (value: number): void => {
      held.push(value)
    }

    const older = remote.load(() => first.promise, apply)
    await remote.load(() => Promise.resolve(2), apply)
    first.resolve(1)

    expect(await older).toBeUndefined()
    expect(held).toStrictEqual([2])
  })

  it('drops the answer and the failure of a read in flight when the reads are dropped', async () => {
    const { remote, shown } = setup()
    const slow = defer<number>()
    const held: number[] = []

    const read = remote.load(
      () => slow.promise,
      (value) => held.push(value),
    )
    remote.dropReads()
    slow.resolve(1)

    expect(await read).toBeUndefined()
    expect(held).toStrictEqual([])
    expect(shown()).toBeUndefined()

    const failing = remote.load(
      () => Promise.reject(new ReportedError('late')),
      () => undefined,
    )
    remote.dropReads()
    await failing
    expect(shown()).toBeUndefined()
  })
})

describe('a call', () => {
  const refused = (): Promise<Result<number, Refusal>> =>
    Promise.resolve({ ok: false, error: { code: 'busy' } })
  const given = (): Promise<Result<number, Refusal>> => Promise.resolve({ ok: true, value: 3 })

  it('answers the value after its step ran', async () => {
    const { remote } = setup()
    const seen: number[] = []

    const answer = await remote.run(given, {
      onValue: (value) => {
        seen.push(value)
      },
    })

    expect(answer).toStrictEqual({ ok: true, value: 3 })
    expect(seen).toStrictEqual([3])
  })

  it('answers the words of a refusal after its step ran with the refusal as given', async () => {
    const { remote } = setup()
    const seen: string[] = []

    const answer = await remote.run(refused, {
      onFailure: (failure) => {
        seen.push(failure.code)
      },
    })

    expect(answer).toStrictEqual({ ok: false, error: 'Refused: busy' })
    expect(seen).toStrictEqual(['busy'])
  })

  it('words a refusal with the description of the call where one is given', async () => {
    const { remote } = setup()

    const answer = await remote.run(refused, { describe: (failure) => `Not now: ${failure.code}` })

    expect(answer).toStrictEqual({ ok: false, error: 'Not now: busy' })
  })

  it('answers the reason of a fault, shown as the code of the fault unless it is reported', async () => {
    const { remote } = setup()

    const reported = await remote.run(() => Promise.reject(new ReportedError('no vault is open')))
    const other = await remote.run(() => Promise.reject(new Error('socket hang up')))

    expect(reported).toStrictEqual({ ok: false, error: 'no vault is open' })
    expect(other).toStrictEqual({ ok: false, error: 'Numen is not responding; retrying' })
  })
})
