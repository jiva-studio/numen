/**
 * What the phone asks of its native half before it shows the recovery words, and the reason it shows when the phone
 * rejects the call. The native half is the NumenCore plugin of Capacitor.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type * as Capacitor from '@capacitor/core'
import { createRecoveryWordsApi } from './recoveryWords'

const numenCore = vi.hoisted(() => ({
  checkScreenLock: vi.fn(async (): Promise<void> => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

beforeEach(() => {
  numenCore.checkScreenLock.mockReset().mockResolvedValue(undefined)
})

describe('createRecoveryWordsApi', () => {
  it('asks the phone for its screen lock', async () => {
    expect(await createRecoveryWordsApi().checkScreenLock()).toStrictEqual({ ok: true, value: undefined })
    expect(numenCore.checkScreenLock).toHaveBeenCalledTimes(1)
  })

  it('shows the text of the phone without the spaces around it', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('  the screen lock did not pass\n'))

    expect(await createRecoveryWordsApi().checkScreenLock()).toStrictEqual({
      ok: false,
      error: 'the screen lock did not pass',
    })
  })

  it('shows a reason when the phone gives an empty text', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('  '))

    const checked = await createRecoveryWordsApi().checkScreenLock()

    expect(checked.ok).toBe(false)
    expect(checked.ok ? '' : checked.error.trim()).not.toBe('')
  })

  it('shows a reason when the phone rejects the call with no error', async () => {
    numenCore.checkScreenLock.mockRejectedValue('denied')

    const checked = await createRecoveryWordsApi().checkScreenLock()

    expect(checked.ok).toBe(false)
    expect(checked.ok ? '' : checked.error.trim()).not.toBe('')
  })
})
