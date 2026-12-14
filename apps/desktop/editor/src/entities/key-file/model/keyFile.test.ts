import { describe, expect, it, vi } from 'vitest'
import type { KeyFileApi } from '../api/keyFile'
import type { KeyFileState } from '../lib/types'
import { createKeyFileStore } from './keyFile'

const NO_KEYCHAIN: KeyFileState = {
  isInUse: true,
  mode: 'unset',
  isChoiceNeeded: true,
  isLocked: false,
  warning: 'No keychain.',
}

const LOCKED: KeyFileState = {
  ...NO_KEYCHAIN,
  mode: 'passphrase',
  isChoiceNeeded: false,
  isLocked: true,
}

const createApi = (overrides: Partial<KeyFileApi> = {}): KeyFileApi => ({
  getState: () => Promise.resolve(NO_KEYCHAIN),
  choose: () => Promise.resolve({ ok: true, value: undefined }),
  unlock: () => Promise.resolve({ ok: true, value: undefined }),
  ...overrides,
})

const refused = { ok: false, error: 'not kept' } as const
const kept = { ok: true, value: 'identity' } as const

describe('createKeyFileStore', () => {
  it('returns a call that worked without asking anything', async () => {
    const store = createKeyFileStore(createApi(), vi.fn())

    const answer = await store.retryAfterAsking(() => Promise.resolve(kept))

    expect(answer).toBe(kept)
    expect(store.request.value).toBeUndefined()
  })

  it('returns the refusal without a question when the way to keep the keys is not chosen', async () => {
    const store = createKeyFileStore(createApi(), vi.fn())
    const call = vi.fn().mockResolvedValue(refused)

    expect(await store.retryAfterAsking(call)).toBe(refused)
    expect(call).toHaveBeenCalledTimes(1)
    expect(store.request.value).toBeUndefined()
  })

  it('asks the passphrase that protects the keys and keeps the file with it', async () => {
    const choose = vi.fn().mockResolvedValue({ ok: true, value: undefined })
    const store = createKeyFileStore(createApi({ choose }), vi.fn())

    store.dialog.askPassphrase()
    expect(store.request.value).toBe('passphrase')
    await store.dialog.choose('passphrase', 'moon river')

    expect(choose).toHaveBeenCalledWith('passphrase', 'moon river')
    expect(store.request.value).toBeUndefined()
  })

  it('asks for the passphrase when the file is locked, then calls again', async () => {
    const store = createKeyFileStore(
      createApi({ getState: () => Promise.resolve(LOCKED) }),
      vi.fn(),
    )
    const call = vi.fn().mockResolvedValueOnce(refused).mockResolvedValueOnce(kept)

    const pending = store.retryAfterAsking(call)
    await vi.waitFor(() => expect(store.request.value).toBe('unlock'))
    await store.dialog.unlock('moon river')

    expect(await pending).toBe(kept)
    expect(call).toHaveBeenCalledTimes(2)
    expect(store.request.value).toBeUndefined()
  })

  it('returns the refusal when the person cancels', async () => {
    const store = createKeyFileStore(
      createApi({ getState: () => Promise.resolve(LOCKED) }),
      vi.fn(),
    )
    const call = vi.fn().mockResolvedValue(refused)

    const pending = store.retryAfterAsking(call)
    await vi.waitFor(() => expect(store.request.value).toBe('unlock'))
    store.dialog.cancel()

    expect(await pending).toBe(refused)
    expect(call).toHaveBeenCalledTimes(1)
  })

  it('keeps the question open with a plain line when the passphrase is wrong', async () => {
    const store = createKeyFileStore(
      createApi({
        getState: () => Promise.resolve(LOCKED),
        unlock: () =>
          Promise.resolve({ ok: false, error: { error: 'wrongPassphrase', message: 'wrong' } }),
      }),
      vi.fn(),
    )
    const pending = store.retryAfterAsking(() => Promise.resolve(refused))
    await vi.waitFor(() => expect(store.request.value).toBe('unlock'))

    await store.dialog.unlock('guess')

    expect(store.problem.value).toBe('This passphrase does not open your keys. Try again.')
    expect(store.request.value).toBe('unlock')
    store.dialog.cancel()
    await pending
  })

  it('reports an error when the state cannot be read', async () => {
    const notify = vi.fn()
    const store = createKeyFileStore(
      createApi({ getState: () => Promise.reject(new Error('down')) }),
      notify,
    )

    expect(await store.load()).toBeUndefined()
    expect(notify).toHaveBeenCalledWith(expect.stringContaining('could not be read'), 'error')
  })
})
