/**
 * The backup of the recovery words the core of the phone keeps: the words shown after the screen lock, the check of
 * three of them, which makes the backup, and the line under the words after they were copied or not. The native half is
 * the NumenCore plugin of Capacitor.
 */
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import type * as Capacitor from '@capacitor/core'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { createIdentityApi } from '@/entities/identity'
import { SCREEN_LOCK_CANCELED } from '@/shared/api/numenCore'
import { createRecoveryWordsApi } from '@/shared/api/recoveryWords'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import {
  RECOVERY_WORDS,
  createScriptedIdentityRpc,
  type IdentityAnswer,
} from '@/shared/testing/identityWire'
import { useRecoveryWords } from './useRecoveryWords'

const numenCore = vi.hoisted(() => ({
  checkScreenLock: vi.fn(async (): Promise<void> => undefined),
  copySensitiveText: vi.fn(async (_text: { text: string }): Promise<void> => undefined),
  shareText: vi.fn(async (_text: { text: string }): Promise<void> => undefined),
}))

vi.mock('@capacitor/core', async (importOriginal) => ({
  ...(await importOriginal<typeof Capacitor>()),
  registerPlugin: () => numenCore,
}))

const drawPositions = (): ((limit: number) => number) => {
  const draws = [6, 2, 8]
  return (limit) => Math.min(draws.shift() ?? 0, limit - 1)
}

const NO_NOTICE = { text: '', isProblem: false }

const NO_KEPT_WORDS = {
  error: WIRE_ERROR_CODE.NOT_FOUND,
  detail: 'this device keeps no recovery words',
}

const RIGHT_ANSWERS = [
  { position: 3, word: 'thank' },
  { position: 7, word: 'worth' },
  { position: 11, word: 'orbit' },
]

const getSentPositions = (confirm: Mock<IdentityAnswer<'confirmRecoveryWords'>>) =>
  confirm.mock.calls.map(([sent]) => sent.answers.map(({ position, word }) => ({ position, word })))

function openBackup() {
  const getRecoveryWords = vi.fn<IdentityAnswer<'getRecoveryWords'>>(() => ({
    words: [...RECOVERY_WORDS],
  }))
  const confirmRecoveryWords = vi.fn<IdentityAnswer<'confirmRecoveryWords'>>(() => ({}))
  const failures: ActionFailure[] = []
  const words = useRecoveryWords(
    {
      identity: createIdentityApi(
        createScriptedIdentityRpc({ getRecoveryWords, confirmRecoveryWords }),
      ),
      words: createRecoveryWordsApi(),
    },
    (failure) => failures.push(failure),
    drawPositions(),
  )
  return { getRecoveryWords, confirmRecoveryWords, words, failures }
}

function enterWords(words: ReturnType<typeof openBackup>['words'], typed: string[]): void {
  words.check.positions.value.forEach((position, index) => words.check.setEntered(position, typed[index] ?? ''))
}

beforeEach(() => {
  numenCore.checkScreenLock.mockReset().mockResolvedValue(undefined)
  numenCore.copySensitiveText.mockReset().mockResolvedValue(undefined)
  numenCore.shareText.mockReset().mockResolvedValue(undefined)
})

describe('useRecoveryWords showing the kept words', () => {
  it('shows the words the core keeps once the screen lock passed', async () => {
    const { getRecoveryWords, words } = openBackup()

    await words.actions.open('show')

    expect(numenCore.checkScreenLock).toHaveBeenCalledTimes(1)
    expect(getRecoveryWords).toHaveBeenCalledTimes(1)
    expect(words.step.value).toBe('words')
    expect(words.shown.value).toStrictEqual(RECOVERY_WORDS)
  })

  it('asks the core for no word and leaves no notice when the person canceled the screen lock', async () => {
    numenCore.checkScreenLock.mockRejectedValue(
      Object.assign(new Error('Authentication canceled'), { code: SCREEN_LOCK_CANCELED }),
    )
    const { getRecoveryWords, words, failures } = openBackup()

    await words.actions.open('show')

    expect(getRecoveryWords).not.toHaveBeenCalled()
    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([])
  })

  it('asks the core for no word when the screen lock did not pass, and says why', async () => {
    numenCore.checkScreenLock.mockRejectedValue(new Error('Too many attempts'))
    const { getRecoveryWords, words, failures } = openBackup()

    await words.actions.open('show')

    expect(getRecoveryWords).not.toHaveBeenCalled()
    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([
      { title: 'Recovery words not shown', reason: 'The screen lock did not pass' },
    ])
  })

  it('hides the words and leaves them in the core', async () => {
    const { confirmRecoveryWords, words } = openBackup()
    await words.actions.open('show')

    words.actions.hide()

    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
    expect(confirmRecoveryWords).not.toHaveBeenCalled()
  })
})

describe('useRecoveryWords hiding the words', () => {
  it('shows no words that arrive after the words were hidden', async () => {
    let unlock: () => void = () => undefined
    numenCore.checkScreenLock.mockReturnValue(new Promise((resolve) => (unlock = () => resolve(undefined))))
    const { words } = openBackup()

    const opening = words.actions.open('show')
    words.actions.hide()
    unlock()
    await opening

    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
  })
})

describe('useRecoveryWords checking three words', () => {
  it('asks for the words #3, #7 and #11 after the person wrote the words down', async () => {
    const { words } = openBackup()
    await words.actions.open('check')

    words.actions.startCheck()

    expect(words.step.value).toBe('check')
    expect(words.check.positions.value).toStrictEqual([3, 7, 11])
  })

  it('makes the backup with three right words, hides the words and says they were checked', async () => {
    const { confirmRecoveryWords, words } = openBackup()
    await words.actions.open('check')
    words.actions.startCheck()
    enterWords(words, ['thank', 'Worth ', 'orbit'])

    expect(await words.actions.confirm()).toBe(true)

    expect(getSentPositions(confirmRecoveryWords)).toStrictEqual([RIGHT_ANSWERS])
    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
    expect(words.notice.value).toStrictEqual({ text: 'Recovery words checked', isProblem: false })
  })

  it('marks a wrong word, keeps the check open and sends nothing to the core', async () => {
    const { confirmRecoveryWords, words } = openBackup()
    await words.actions.open('check')
    words.actions.startCheck()
    enterWords(words, ['thank', 'wave', 'orbit'])

    expect(await words.actions.confirm()).toBe(false)

    expect(words.check.wrong.value).toStrictEqual([7])
    expect(words.step.value).toBe('check')
    expect(confirmRecoveryWords).not.toHaveBeenCalled()
    expect(words.notice.value).toStrictEqual({ text: 'Some words are not valid.', isProblem: true })
  })

  it('takes the mark off a word once the person types it again', async () => {
    const { words } = openBackup()
    await words.actions.open('check')
    words.actions.startCheck()
    enterWords(words, ['thank', 'wave', 'orbit'])
    await words.actions.confirm()

    words.check.setEntered(7, 'worth')

    expect(words.check.wrong.value).toStrictEqual([])
  })

  it('goes back from the check to the words', async () => {
    const { words } = openBackup()
    await words.actions.open('check')
    words.actions.startCheck()

    words.actions.back()

    expect(words.step.value).toBe('words')
    expect(words.shown.value).toStrictEqual(RECOVERY_WORDS)
  })

  it('checks the words of a new identity it is given, without the screen lock', async () => {
    const { confirmRecoveryWords, words } = openBackup()

    words.actions.startCheck(RECOVERY_WORDS)
    enterWords(words, ['thank', 'worth', 'orbit'])

    expect(await words.actions.confirm()).toBe(true)
    expect(numenCore.checkScreenLock).not.toHaveBeenCalled()
    expect(getSentPositions(confirmRecoveryWords)).toStrictEqual([RIGHT_ANSWERS])
  })
})

describe('useRecoveryWords handing the words off the phone', () => {
  it('copies the words numbered one a line and says the clipboard is cleared in a minute', async () => {
    const { words } = openBackup()

    await words.handOff.copy(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual({
      text: 'Copied. The clipboard is cleared in a minute.',
      isProblem: false,
    })
    const copied = numenCore.copySensitiveText.mock.calls[0]?.[0].text ?? ''
    expect(copied.startsWith('1. legal\n2. winner\n3. thank\n')).toBe(true)
    expect(copied.endsWith('\n12. yellow')).toBe(true)
  })

  it('reports why the words were not copied', async () => {
    numenCore.copySensitiveText.mockRejectedValue(new Error('the clipboard is busy'))
    const { words, failures } = openBackup()

    await words.handOff.copy(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([
      { title: 'Recovery words not copied', reason: 'The phone could not do it' },
    ])
  })

  it('reports why the share sheet did not open', async () => {
    numenCore.shareText.mockRejectedValue(new Error('no app can share text'))
    const { words, failures } = openBackup()

    await words.handOff.share(RECOVERY_WORDS)

    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([
      { title: 'Recovery words not saved', reason: 'The phone could not do it' },
    ])
  })
})

describe('useRecoveryWords before anything is shown', () => {
  it('shows nothing and hides the words on Done before any check', async () => {
    const { words } = openBackup()

    expect(words.step.value).toBe('hidden')
    expect(words.purpose.value).toBe('show')
    words.actions.finish()
    expect(words.step.value).toBe('hidden')
  })
})

describe('useRecoveryWords when the core keeps no words', () => {
  it('says why the words could not be shown and shows none', async () => {
    const { getRecoveryWords, words, failures } = openBackup()
    getRecoveryWords.mockReturnValue(NO_KEPT_WORDS)

    await words.actions.open('show')

    expect(getRecoveryWords).toHaveBeenCalledTimes(1)
    expect(words.step.value).toBe('hidden')
    expect(words.shown.value).toStrictEqual([])
    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([
      { title: 'Recovery words not shown', reason: 'This device keeps no recovery words' },
    ])
  })

  it('says why the words could not be checked and keeps the check open', async () => {
    const { confirmRecoveryWords, words, failures } = openBackup()
    confirmRecoveryWords.mockReturnValue(NO_KEPT_WORDS)
    words.actions.startCheck(RECOVERY_WORDS)
    enterWords(words, ['thank', 'worth', 'orbit'])

    expect(await words.actions.confirm()).toBe(false)

    expect(confirmRecoveryWords).toHaveBeenCalledTimes(1)
    expect(words.step.value).toBe('check')
    expect(words.isBusy.value).toBe(false)
    expect(words.notice.value).toStrictEqual(NO_NOTICE)
    expect(failures).toStrictEqual([
      { title: 'Recovery words not checked', reason: 'This device keeps no recovery words' },
    ])
  })
})

describe('useRecoveryWords going back from the check', () => {
  it('returns to the check on Done after the person went back to the words of a new identity', async () => {
    const { words } = openBackup()
    words.actions.startCheck(RECOVERY_WORDS)
    words.actions.back()

    words.actions.finish()

    expect(words.purpose.value).toBe('check')
    expect(words.step.value).toBe('check')
  })

  it('forgets the words typed and the marks of the check when the words are hidden', async () => {
    const { words } = openBackup()
    words.actions.startCheck(RECOVERY_WORDS)
    enterWords(words, ['thank', 'wave', 'orbit'])
    await words.actions.confirm()

    words.actions.hide()

    expect(words.check.positions.value).toStrictEqual([])
    expect(words.check.entered.value).toStrictEqual({})
    expect(words.check.wrong.value).toStrictEqual([])
  })
})

describe('useRecoveryWords confirming twice', () => {
  it('is busy while the backup is made and makes it once for two taps', async () => {
    const { confirmRecoveryWords, words } = openBackup()
    words.actions.startCheck(RECOVERY_WORDS)
    enterWords(words, ['thank', 'worth', 'orbit'])

    const first = words.actions.confirm()
    expect(words.isBusy.value).toBe(true)
    const second = words.actions.confirm()

    expect(await second).toBe(false)
    expect(await first).toBe(true)
    expect(confirmRecoveryWords).toHaveBeenCalledTimes(1)
    expect(words.isBusy.value).toBe(false)
  })
})
