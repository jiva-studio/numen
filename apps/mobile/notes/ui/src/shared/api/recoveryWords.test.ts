/**
 * What the phone asks of its native half for the recovery words, and the reason it shows when the phone rejects the
 * call. The native half is the NumenCore plugin of Capacitor.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type * as Capacitor from '@capacitor/core'
import { createRecoveryWordsApi } from './recoveryWords'

const numenCore = vi.hoisted(() => ({
  markRecoveryWordsSaved: vi.fn(async (): Promise<void> => undefined),
  getRecoveryWordsState: vi.fn(async () => ({ isKept: true, isSaved: false })),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

beforeEach(() => {
  numenCore.markRecoveryWordsSaved.mockReset().mockResolvedValue(undefined)
  numenCore.getRecoveryWordsState.mockReset().mockResolvedValue({ isKept: true, isSaved: false })
})

describe('createRecoveryWordsApi', () => {
  it('marks the kept words saved on the phone', async () => {
    expect(await createRecoveryWordsApi().markSaved()).toStrictEqual({ ok: true, value: undefined })
    expect(numenCore.markRecoveryWordsSaved).toHaveBeenCalledTimes(1)
  })

  it('shows the text of the phone without the spaces around it', async () => {
    numenCore.getRecoveryWordsState.mockRejectedValue(new Error('  the keystore is locked\n'))

    expect(await createRecoveryWordsApi().getState()).toStrictEqual({ ok: false, error: 'the keystore is locked' })
  })

  it('shows a reason when the phone gives an empty text', async () => {
    numenCore.getRecoveryWordsState.mockRejectedValue(new Error('  '))

    const state = await createRecoveryWordsApi().getState()

    expect(state.ok).toBe(false)
    expect(state.ok ? '' : state.error.trim()).not.toBe('')
  })

  it('shows a reason when the phone rejects the call with no error', async () => {
    numenCore.getRecoveryWordsState.mockRejectedValue('denied')

    const state = await createRecoveryWordsApi().getState()

    expect(state.ok).toBe(false)
    expect(state.ok ? '' : state.error.trim()).not.toBe('')
  })
})
