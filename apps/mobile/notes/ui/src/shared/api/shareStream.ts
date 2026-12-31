/** One read of a shared stream: what it gave, and the read after it, which every follower shares. */
interface Step<Event, End> {
  readonly result: IteratorResult<Event, End>
  readonly readNext: () => Promise<Step<Event, End>>
}

/** The open stream: its last event, if it gave one, and the read after it. */
interface Share<Event, End> {
  readonly controller: AbortController
  last: { readonly value: Event } | undefined
  readNext: () => Promise<Step<Event, End>>
  followerCount: number
}

/** Waits for `pending`, or until `signal` aborts, which gives undefined. */
async function waitUnlessAborted<T>(
  pending: Promise<T>,
  signal: AbortSignal,
): Promise<T | undefined> {
  const wait = new AbortController()
  const aborted = new Promise<undefined>((resolve) => {
    signal.addEventListener('abort', () => resolve(undefined), { signal: wait.signal })
  })
  try {
    return await Promise.race([pending, aborted])
  } finally {
    wait.abort()
  }
}

/**
 * Gives all followers one stream of `open`, which is opened for the first of them and aborted when the last one left.
 * A follower that comes while the stream is open first gets what `getReplay` makes of the last event. Each follower
 * ends as the stream does, or with undefined when its own signal aborts.
 */
export function shareStream<Event, End>(
  open: (signal: AbortSignal) => AsyncGenerator<Event, End>,
  getReplay: (last: Event) => Event = (last) => last,
): (signal: AbortSignal) => AsyncGenerator<Event, End | undefined> {
  let current: Share<Event, End> | undefined

  function createShare(): Share<Event, End> {
    const controller = new AbortController()
    const source = open(controller.signal)
    const drop = (): void => {
      if (current === share) current = undefined
    }
    const read = async (): Promise<Step<Event, End>> => {
      try {
        const step = { result: await source.next(), readNext: createReader() }
        share.readNext = step.readNext
        if (step.result.done === true) drop()
        else share.last = { value: step.result.value }
        return step
      } catch (error) {
        drop()
        throw error
      }
    }
    function createReader(): () => Promise<Step<Event, End>> {
      let reading: Promise<Step<Event, End>> | undefined
      return () => (reading ??= read())
    }
    const share: Share<Event, End> = {
      controller,
      last: undefined,
      readNext: createReader(),
      followerCount: 0,
    }
    return share
  }

  function join(signal: AbortSignal) {
    const share = (current ??= createShare())
    share.followerCount += 1
    let isFollowing = true
    const leave = (): void => {
      if (!isFollowing) return
      isFollowing = false
      signal.removeEventListener('abort', leave)
      share.followerCount -= 1
      if (share.followerCount > 0) return
      if (current === share) current = undefined
      share.controller.abort()
    }
    signal.addEventListener('abort', leave)
    return { share, leave }
  }

  return async function* followStream(signal) {
    const isStopped = (): boolean => signal.aborted
    if (isStopped()) return undefined
    const { share, leave } = join(signal)
    try {
      let { readNext } = share
      if (share.last) yield getReplay(share.last.value)
      while (!isStopped()) {
        const step = await waitUnlessAborted(readNext(), signal)
        if (step === undefined) return undefined
        if (step.result.done === true) return step.result.value
        readNext = step.readNext
        yield step.result.value
      }
      return undefined
    } finally {
      leave()
    }
  }
}
