/**
 * What the phone asks of its native half before it shows the recovery words, and the reason it shows when the phone
 * rejects the call. The native half is the NumenCore plugin of Capacitor.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type * as Capacitor from '@capacitor/core'
import { setLanguage } from '@numen/ui'
import { SCREEN_LOCK_CANCELED } from './numenCore'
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

afterEach(() => setLanguage('en'))

describe('createRecoveryWordsApi', () => {
  it('asks the phone for its screen lock', async () => {
    expect(await createRecoveryWordsApi().checkScreenLock()).toStrictEqual({ ok: true, value: true })
    expect(numenCore.checkScreenLock).toHaveBeenCalledTimes(1)
  })

  it('returns false when the person canceled the screen lock', async () => {
    const rejection = Object.assign(new Error('Authentication canceled'), { code: SCREEN_LOCK_CANCELED })
    numenCore.checkScreenLock.mockRejectedValue(rejection)

    expect(await createRecoveryWordsApi().checkScreenLock()).toStrictEqual({ ok: true, value: false })
  })

  it('gives the phone and the person the texts of the window in Russian', async () => {
    setLanguage('ru')
    numenCore.checkScreenLock.mockRejectedValue(new Error('Too many attempts'))

    const checked = await createRecoveryWordsApi().checkScreenLock()

    expect(numenCore.checkScreenLock).toHaveBeenCalledWith({
      title: 'Слова восстановления',
      description: 'Разблокируйте, чтобы использовать слова восстановления своей идентичности',
    })
    expect(checked).toStrictEqual({ ok: false, error: 'блокировка экрана не снята' })
  })
})
