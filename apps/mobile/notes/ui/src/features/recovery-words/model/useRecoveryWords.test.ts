/**
 * The recovery words the phone keeps behind its screen lock: what the phone says it keeps, and the line under the words
 * after they were kept, copied or not. The native half is the NumenCore plugin of Capacitor.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type * as Capacitor from '@capacitor/core'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import { RECOVERY_WORDS } from '@/shared/testing/identityCore'
import { useRecoveryWords } from './useRecoveryWords'

type KeptState = { isKept: boolean; isSaved: boolean }

const numenCore = vi.hoisted(() => ({
  saveRecoveryWords: vi.fn(async (_words: { words: string[]; isSaved: boolean }): Promise<void> => undefined),
  getRecoveryWordsState: vi.fn(async (): Promise<KeptState> => ({ isKept: false, isSaved: false })),
  copySensitiveText: vi.fn(async (_text: { text: string }): Promise<void> => undefined),
  shareText: vi.fn(async (_text: { text: string }): Promise<void> => undefined),
  readRecoveryWords: vi.fn(async () => ({ words: [] as string[] })),
  markRecoveryWordsSaved: vi.fn(async (): Promise<void> => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

beforeEach(() => {
  numenCore.saveRecoveryWords.mockReset().mockResolvedValue(undefined)
  numenCore.getRecoveryWordsState.mockReset().mockResolvedValue({ isKept: false, isSaved: false })
  numenCore.copySensitiveText.mockReset().mockResolvedValue(undefined)
  numenCore.shareText.mockReset().mockResolvedValue(undefined)
  numenCore.readRecoveryWords.mockReset().mockResolvedValue({ words: [...RECOVERY_WORDS] })
  numenCore.markRecoveryWordsSaved.mockReset().mockResolvedValue(undefined)
})

describe('useRecoveryWords', () => {
  it('holds that no words are kept until the phone answers', async () => {
    numenCore.getRecoveryWordsState.mockResolvedValue({ isKept: true, isSaved: true })

    const words = useRecoveryWords(createRecoveryWordsApi())

    expect(words.state.value).toStrictEqual({ isKept: false, isSaved: false })
    await flushPromises()
    expect(words.state.value).toStrictEqual({ isKept: true, isSaved: true })
  })

  it('holds that no words are kept when the phone cannot say', async () => {
    numenCore.getRecoveryWordsState.mockRejectedValue(new Error('the keystore is locked'))

    const words = useRecoveryWords(createRecoveryWordsApi())
    await flushPromises()

    expect(words.state.value).toStrictEqual({ isKept: false, isSaved: false })
  })

  it('keeps what it saved when the phone answers what it kept before', async () => {
    let answer: (state: KeptState) => void = () => undefined
    numenCore.getRecoveryWordsState.mockReturnValue(
      new Promise<KeptState>((resolve) => {
        answer = resolve
      }),
    )
    const words = useRecoveryWords(createRecoveryWordsApi())

    expect(await words.save(RECOVERY_WORDS, false)).toBe(true)
    answer({ isKept: false, isSaved: false })
    await flushPromises()

    expect(words.state.value).toStrictEqual({ isKept: true, isSaved: false })
  })

  it('says as a problem why the phone did not keep the words', async () => {
    numenCore.saveRecoveryWords.mockRejectedValue(new Error('the keystore is locked'))
    const words = useRecoveryWords(createRecoveryWordsApi())

    expect(await words.save(RECOVERY_WORDS, true)).toBe(false)

    expect(words.notice.value).toStrictEqual({
      text: 'The recovery words could not be kept on this phone: the keystore is locked',
      isProblem: true,
    })
  })

  it('copies the words numbered one a line and says the clipboard is cleared in a minute', async () => {
    const words = useRecoveryWords(createRecoveryWordsApi())

    await words.copy(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual({ text: 'Copied. The clipboard is cleared in a minute.', isProblem: false })
    const copied = numenCore.copySensitiveText.mock.calls[0]?.[0].text ?? ''
    expect(copied.startsWith('1. legal\n2. winner\n3. thank\n')).toBe(true)
    expect(copied.endsWith('\n12. yellow')).toBe(true)
  })

  it('says as a problem why the words were not copied', async () => {
    numenCore.copySensitiveText.mockRejectedValue(new Error('the clipboard is busy'))
    const words = useRecoveryWords(createRecoveryWordsApi())

    await words.copy(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual({
      text: 'The recovery words could not be saved: the clipboard is busy',
      isProblem: true,
    })
  })

  it('says as a problem why the share sheet did not open', async () => {
    numenCore.shareText.mockRejectedValue(new Error('no app can share text'))
    const words = useRecoveryWords(createRecoveryWordsApi())

    await words.share(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual({
      text: 'The recovery words could not be saved: no app can share text',
      isProblem: true,
    })
  })
})

describe('useRecoveryWords showing the kept words', () => {
  async function showKept(state: KeptState) {
    numenCore.getRecoveryWordsState.mockResolvedValue(state)
    const words = useRecoveryWords(createRecoveryWordsApi())
    await flushPromises()
    await words.show()
    return words
  }

  it('hides the words and marks them saved when the person ticked that they did', async () => {
    const words = await showKept({ isKept: true, isSaved: false })
    expect(words.shown.value).toStrictEqual(RECOVERY_WORDS)

    await words.finish(true)

    expect(words.shown.value).toStrictEqual([])
    expect(numenCore.markRecoveryWordsSaved).toHaveBeenCalledTimes(1)
    expect(words.state.value).toStrictEqual({ isKept: true, isSaved: true })
    expect(words.notice.value).toStrictEqual({ text: '', isProblem: false })
  })

  it('hides the words and marks nothing when the person did not tick that they saved them', async () => {
    const words = await showKept({ isKept: true, isSaved: false })

    await words.finish(false)

    expect(words.shown.value).toStrictEqual([])
    expect(numenCore.markRecoveryWordsSaved).not.toHaveBeenCalled()
    expect(words.state.value).toStrictEqual({ isKept: true, isSaved: false })
  })

  it('marks nothing again for words marked saved before', async () => {
    const words = await showKept({ isKept: true, isSaved: true })

    await words.finish(true)

    expect(words.shown.value).toStrictEqual([])
    expect(numenCore.markRecoveryWordsSaved).not.toHaveBeenCalled()
  })

  it('says why the words were not marked saved, and keeps them not saved', async () => {
    numenCore.markRecoveryWordsSaved.mockRejectedValue(new Error('the keystore is locked'))
    const words = await showKept({ isKept: true, isSaved: false })

    await words.finish(true)

    expect(words.state.value).toStrictEqual({ isKept: true, isSaved: false })
    expect(words.notice.value).toStrictEqual({
      text: 'The recovery words could not be kept on this phone: the keystore is locked',
      isProblem: true,
    })
  })

  it('keeps the words marked saved when the phone answers what it kept before', async () => {
    let answer: (state: KeptState) => void = () => undefined
    numenCore.getRecoveryWordsState.mockReturnValue(
      new Promise<KeptState>((resolve) => {
        answer = resolve
      }),
    )
    const words = useRecoveryWords(createRecoveryWordsApi())
    await words.finish(true)

    answer({ isKept: true, isSaved: false })
    await flushPromises()

    expect(words.state.value.isSaved).toBe(true)
  })
})
