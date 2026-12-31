import { describe, expect, it } from 'vitest'
import { shareStream } from './shareStream'

type Read = IteratorResult<string, string>

/** A source of streams that wait for what the test sends; `opened` holds the signal of each stream. */
function createSource() {
  const opened: AbortSignal[] = []
  let resolve: (read: Read | Promise<Read>) => void
  let pending: Promise<Read>
  const wait = (): void => {
    pending = new Promise((settle) => {
      resolve = settle
    })
  }
  const settle = (read: Read | Promise<Read>): void => {
    const current = resolve
    wait()
    current(read)
  }
  wait()
  return {
    opened,
    async *open(signal: AbortSignal): AsyncGenerator<string, string> {
      opened.push(signal)
      for (;;) {
        const read = await pending
        if (read.done === true) return read.value
        yield read.value
      }
    },
    send: (value: string): void => settle({ done: false, value }),
    end: (value: string): void => settle({ done: true, value }),
    fail: (message: string): void => settle(Promise.reject(new Error(message))),
  }
}

const createSignal = (): AbortSignal => new AbortController().signal

describe('shareStream', () => {
  it('gives every follower each event of one stream', async () => {
    const source = createSource()
    const follow = shareStream(source.open)
    const followers = [follow(createSignal()), follow(createSignal())]

    for (const value of ['Anemone', 'Bluebell']) {
      const reads = followers.map((follower) => follower.next())
      source.send(value)
      expect(await Promise.all(reads)).toStrictEqual([
        { done: false, value },
        { done: false, value },
      ])
    }

    expect(source.opened).toHaveLength(1)
  })

  it('gives a later follower the replay of the last event and then the next events', async () => {
    const source = createSource()
    const follow = shareStream(source.open, (last) => `${last} again`)
    const first = follow(createSignal()).next()
    source.send('Anemone')
    await first

    const late = follow(createSignal())
    expect(await late.next()).toStrictEqual({ done: false, value: 'Anemone again' })
    const next = late.next()
    source.send('Bluebell')

    expect(await next).toStrictEqual({ done: false, value: 'Bluebell' })
    expect(source.opened).toHaveLength(1)
  })

  it('aborts the stream when the last follower left and opens another for the next one', async () => {
    const source = createSource()
    const follow = shareStream(source.open)
    const [first, second] = [new AbortController(), new AbortController()]
    const reads = [follow(first.signal).next(), follow(second.signal).next()]

    first.abort()
    expect(await reads[0]).toStrictEqual({ done: true, value: undefined })
    expect(source.opened[0]?.aborted).toBe(false)
    second.abort()
    expect(await reads[1]).toStrictEqual({ done: true, value: undefined })
    expect(source.opened[0]?.aborted).toBe(true)

    const next = follow(createSignal()).next()
    source.send('Bluebell')
    expect(await next).toStrictEqual({ done: false, value: 'Bluebell' })
    expect(source.opened).toHaveLength(2)
  })

  it('aborts the stream when its follower stops reading', async () => {
    const source = createSource()
    const follower = shareStream(source.open)(createSignal())
    const first = follower.next()
    source.send('Anemone')
    await first

    await follower.return(undefined)

    expect(source.opened[0]?.aborted).toBe(true)
  })

  it('ends every follower as the stream ends and opens another stream after it', async () => {
    const source = createSource()
    const follow = shareStream(source.open)
    const ends = [follow(createSignal()).next(), follow(createSignal()).next()]
    source.end('no identity')

    expect(await Promise.all(ends)).toStrictEqual([
      { done: true, value: 'no identity' },
      { done: true, value: 'no identity' },
    ])
    const failures = Promise.allSettled([
      follow(createSignal()).next(),
      follow(createSignal()).next(),
    ])
    source.fail('the core stopped')

    expect((await failures).map((one) => one.status)).toStrictEqual(['rejected', 'rejected'])
    expect(source.opened).toHaveLength(2)
  })

  it('opens no stream for a signal that is aborted', async () => {
    const source = createSource()

    const read = await shareStream(source.open)(AbortSignal.abort()).next()

    expect(read).toStrictEqual({ done: true, value: undefined })
    expect(source.opened).toHaveLength(0)
  })
})
