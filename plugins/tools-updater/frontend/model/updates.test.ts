import { describe, expect, it, vi } from 'vitest'
import type { AppInfo, JsonValue } from '@numen/plugin-sdk'
import type { Status } from '../api/updater'
import { createUpdates, type Timer, type Updates } from './updates'
import { DEFAULT_INTERVAL_HOURS } from './intervalDefault'
import { FIRST_CHECK_DELAY_MS, RETRY_DELAYS_MS, SETTLE_DELAY_MS, getIntervalMs } from './waits'

const APP: AppInfo = { name: 'numen', version: '2026.9.0', build: 900, platform: 'windows' }
const HOUR = 60 * 60 * 1000

const UPDATE: NonNullable<Status['update']> = {
  version: '2026.10.1',
  build: 950,
  channel: 'stable',
  releasedAt: '2026-10-15T12:00:00Z',
  notesUrl: 'https://github.com/jiva-studio/numen/releases/tag/v2026.10.1',
  downloadUrl: 'https://dl.numen.md/releases/v2026.10.1/numen-windows-setup.exe',
}

const AVAILABLE: Status = {
  state: 'available',
  update: UPDATE,
}

const createFakeTimer = () => {
  const waits = new Map<number, { run: () => void; delayMs: number }>()
  let next = 1
  const clear = vi.fn((handle: number) => {
    waits.delete(handle)
  })
  const timer: Timer = {
    set: (run, delayMs) => {
      const handle = next++
      waits.set(handle, { run, delayMs })
      return handle
    },
    clear,
  }
  return {
    timer,
    clear,
    delays: () => [...waits.values()].map((one) => one.delayMs),
    runNext: async () => {
      const [handle, wait] = [...waits.entries()][0] ?? []
      if (handle === undefined || !wait) throw new Error('no wait is pending')
      waits.delete(handle)
      wait.run()
      await flush()
    },
  }
}

const flush = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

const startAndCheck = async (
  updates: Updates,
  clock: ReturnType<typeof createFakeTimer>,
): Promise<void> => {
  updates.schedule.start()
  await clock.runNext()
}

const create = (
  answers: Array<Status | 'fail' | 'reject'>,
  initialHours: JsonValue | undefined = 4,
) => {
  let hours: JsonValue | undefined = initialHours
  const clock = createFakeTimer()
  const queue = [...answers]
  const check = vi.fn(async () => {
    const answer = queue.shift() ?? queue[queue.length - 1]
    if (answer === 'reject') throw new Error('no connection')
    if (answer === 'fail' || answer === undefined) {
      return { ok: false as const, error: { code: 'unavailable', message: 'down' } }
    }
    return { ok: true as const, value: answer }
  })
  const openExternal = vi.fn(async () => ({ ok: true as const, value: null }))
  const updates = createUpdates({
    api: { check },
    app: APP,
    openExternal,
    getIntervalHours: () => hours,
    timer: clock.timer,
  })
  const setHours = (next: JsonValue | undefined) => {
    hours = next
  }
  return { updates, clock, check, openExternal, setHours }
}

describe('the interval between checks', () => {
  it('is the hours of the setting', () => {
    expect(getIntervalMs(1)).toBe(1 * HOUR)
    expect(getIntervalMs(2)).toBe(2 * HOUR)
    expect(getIntervalMs('6')).toBe(6 * HOUR)
  })

  it('is the default where the setting holds no usable number', () => {
    for (const bad of [undefined, 'abc', 0, -3, 0.5, Number.NaN]) {
      expect(getIntervalMs(bad)).toBe(DEFAULT_INTERVAL_HOURS * HOUR)
    }
  })
})

describe('starting the checks', () => {
  it('starts in the unchecked state with no timer scheduled', () => {
    const { updates, clock } = create([AVAILABLE])

    expect(updates.status.value).toEqual({ state: 'unchecked' })
    expect(updates.announced.value).toBeNull()
    updates.schedule.reschedule()
    updates.schedule.checkSoon()
    expect(clock.delays()).toEqual([])
    expect(clock.clear).not.toHaveBeenCalled()
  })

  it('makes no check at the start and checks after the first delay', async () => {
    const { updates, clock, check } = create([AVAILABLE])

    updates.schedule.start()
    await flush()

    expect(check).not.toHaveBeenCalled()
    expect(clock.delays()).toEqual([FIRST_CHECK_DELAY_MS])
    await clock.runNext()

    expect(check).toHaveBeenCalledWith(APP)
    expect(updates.announced.value?.version).toBe('2026.10.1')
  })

  it('checks now on request and waits the interval after it', async () => {
    const { updates, clock, check } = create([AVAILABLE], 2)
    updates.schedule.start()

    updates.schedule.checkNow()
    await flush()

    expect(check).toHaveBeenCalledTimes(1)
    expect(updates.announced.value?.version).toBe('2026.10.1')
    expect(clock.delays()).toEqual([2 * HOUR])
  })

  it('makes no check on request once stopped', async () => {
    const { updates, check } = create([AVAILABLE])
    updates.schedule.start()
    updates.schedule.stop()

    updates.schedule.checkNow()
    await flush()

    expect(check).not.toHaveBeenCalled()
  })

  it('waits the interval of the setting before the next check', async () => {
    const { updates, clock, check } = create([AVAILABLE], 2)
    await startAndCheck(updates, clock)

    expect(clock.delays()).toEqual([2 * HOUR])
    await clock.runNext()

    expect(check).toHaveBeenCalledTimes(2)
  })

  it('announces nothing for a build that is current', async () => {
    const { updates, clock } = create([{ state: 'current', update: UPDATE }])

    await startAndCheck(updates, clock)

    expect(updates.announced.value).toBeNull()
  })

  it('announces nothing when the update version is empty', async () => {
    const { updates, clock } = create([{ state: 'available', update: { ...UPDATE, version: '' } }])

    await startAndCheck(updates, clock)

    expect(updates.announced.value).toBeNull()
  })

  it('announces nothing for an application its store updates', async () => {
    const { updates, clock } = create([{ state: 'managed' }])

    await startAndCheck(updates, clock)

    expect(updates.announced.value).toBeNull()
  })
})

describe('a check that reaches no answer', () => {
  it('shows nothing and is repeated after growing waits', async () => {
    const { updates, clock, check } = create(['fail'])
    await startAndCheck(updates, clock)

    expect(updates.announced.value).toBeNull()
    expect(clock.delays()).toEqual([RETRY_DELAYS_MS[0]])
    await clock.runNext()
    expect(clock.delays()).toEqual([RETRY_DELAYS_MS[1]])
    await clock.runNext()
    await clock.runNext()
    await clock.runNext()

    expect(clock.delays()).toEqual([RETRY_DELAYS_MS[2]])
    expect(check).toHaveBeenCalledTimes(5)
  })

  it('is treated as unreachable when the backend says so', async () => {
    const { updates, clock } = create([{ state: 'unreachable' }, AVAILABLE])
    await startAndCheck(updates, clock)

    expect(updates.status.value).toEqual({ state: 'unchecked' })
    expect(updates.announced.value).toBeNull()
    expect(clock.delays()).toEqual([RETRY_DELAYS_MS[0]])
    await clock.runNext()

    expect(updates.announced.value?.version).toBe('2026.10.1')
  })

  it('is repeated when the call itself rejects', async () => {
    const { updates, clock } = create(['reject'])

    await startAndCheck(updates, clock)

    expect(updates.announced.value).toBeNull()
    expect(clock.delays()).toEqual([RETRY_DELAYS_MS[0]])
  })

  it('is never repeated later than the interval', async () => {
    const { updates, clock } = create(['fail'], 1)
    await startAndCheck(updates, clock)
    for (let i = 0; i < 4; i++) await clock.runNext()

    expect(clock.delays()[0]).toBeLessThanOrEqual(HOUR)
  })
})

describe('dismissing the announcement', () => {
  it('hides the update found, and shows a newer one', async () => {
    const newer: Status = {
      state: 'available',
      update: { ...(AVAILABLE.update as NonNullable<Status['update']>), version: '2026.10.2' },
    }
    const { updates, clock } = create([AVAILABLE, AVAILABLE, newer])
    await startAndCheck(updates, clock)

    updates.announcement.dismiss()
    expect(updates.announced.value).toBeNull()
    await clock.runNext()
    expect(updates.announced.value).toBeNull()
    await clock.runNext()

    expect(updates.announced.value?.version).toBe('2026.10.2')
  })
  it('does not throw when dismissing with no update present', () => {
    const { updates } = create([{ state: 'current' }])

    expect(() => updates.announcement.dismiss()).not.toThrow()
    expect(updates.announced.value).toBeNull()
  })
})

describe('opening the pages of the update', () => {
  it('opens the download and the release notes in the system browser', async () => {
    const { updates, clock, openExternal } = create([AVAILABLE])
    await startAndCheck(updates, clock)

    await updates.announcement.openDownload()
    await updates.announcement.openNotes()

    expect(openExternal).toHaveBeenNthCalledWith(
      1,
      'https://dl.numen.md/releases/v2026.10.1/numen-windows-setup.exe',
    )
    expect(openExternal).toHaveBeenNthCalledWith(
      2,
      'https://github.com/jiva-studio/numen/releases/tag/v2026.10.1',
    )
  })

  it('opens nothing where nothing is announced', async () => {
    const { updates, openExternal } = create([{ state: 'current' }])

    expect(await updates.announcement.openDownload()).toEqual({ ok: true, value: null })
    expect(await updates.announcement.openNotes()).toEqual({ ok: true, value: null })
    expect(openExternal).not.toHaveBeenCalled()
  })
})

describe('changing the settings', () => {
  it('counts the interval again from the change', async () => {
    const { updates, clock, setHours } = create([AVAILABLE], 3)
    await startAndCheck(updates, clock)

    setHours(5)
    updates.schedule.reschedule()

    expect(clock.delays()).toEqual([5 * HOUR])
  })

  it('checks soon after the feed changed, from an unchecked state', async () => {
    const { updates, clock, check } = create([AVAILABLE, { state: 'current' }])
    await startAndCheck(updates, clock)

    updates.schedule.checkSoon()

    expect(updates.status.value.state).toBe('unchecked')
    expect(clock.delays()).toEqual([SETTLE_DELAY_MS])
    await clock.runNext()
    expect(check).toHaveBeenCalledTimes(2)
    expect(updates.announced.value).toBeNull()
  })

  it('keeps the short wait of a feed change when the check of the old feed answers after it', async () => {
    const clock = createFakeTimer()
    let answerOld: (status: Status) => void = () => undefined
    const check = vi.fn(
      () =>
        new Promise<{ ok: true; value: Status }>((resolve) => {
          answerOld = (value) => resolve({ ok: true, value })
        }),
    )
    const updates = createUpdates({
      api: { check },
      app: APP,
      openExternal: async () => ({ ok: true, value: null }),
      getIntervalHours: () => 4,
      timer: clock.timer,
    })
    await startAndCheck(updates, clock)

    updates.schedule.checkSoon()
    answerOld(AVAILABLE)
    await flush()

    expect(updates.status.value).toEqual({ state: 'unchecked' })
    expect(clock.delays()).toEqual([SETTLE_DELAY_MS])
  })
})

describe('stopping the checks', () => {
  it('ends the wait and ignores an answer that arrives later', async () => {
    const { updates, clock } = create([AVAILABLE])
    updates.schedule.start()
    updates.schedule.stop()
    await flush()

    expect(clock.delays()).toEqual([])
    expect(updates.announced.value).toBeNull()
  })
})
