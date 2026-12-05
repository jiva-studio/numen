import { describe, expect, it } from 'vitest'
import { wait, type Clock } from './wait'

describe('wait', () => {
  it('settles when the clock runs what it was given, after the milliseconds asked', async () => {
    const scheduled: { run: () => void; ms: number }[] = []
    const clock: Clock = { setTimeout: (run, ms) => scheduled.push({ run, ms }) }
    let isSettled = false

    const waiting = wait(250, clock).then(() => {
      isSettled = true
    })
    await Promise.resolve()
    expect(isSettled).toBe(false)
    expect(scheduled.map((one) => one.ms)).toStrictEqual([250])

    scheduled[0]?.run()
    await waiting

    expect(isSettled).toBe(true)
  })

  it('settles on the system clock where it is given none', async () => {
    await expect(wait(1)).resolves.toBeUndefined()
  })
})
