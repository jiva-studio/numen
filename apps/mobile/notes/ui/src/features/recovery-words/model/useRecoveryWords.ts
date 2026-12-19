import { ref, shallowRef } from 'vue'
import { formatRecoveryWords, type IdentityApi, type WordAnswer } from '@/entities/identity'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { drawBelow, findWrongPositions, normalizeWord, pickPositions } from '../lib/wordsCheck'
import { WORDS } from '../words'

/** A line under the recovery words: a confirmation, or a problem. */
interface WordsNotice {
  readonly text: string
  readonly isProblem: boolean
}

/** Where the backup stands: nothing shown, the words shown, or the check of three of them. */
type WordsStep = 'hidden' | 'words' | 'check'

/** Why the words are shown: to look at them, or to check three of them next. */
type WordsPurpose = 'show' | 'check'

const NO_NOTICE: WordsNotice = { text: '', isProblem: false }

/**
 * The backup of the recovery words the core keeps until it is made: the words shown after the screen lock, the share
 * sheet and the clipboard to save them with, and the check of three of them, whose right answer makes the backup and
 * deletes the words from the phone. `draw` picks the positions of the check.
 */
export function useRecoveryWords(
  apis: { identity: IdentityApi; words: RecoveryWordsApi },
  draw: (limit: number) => number = drawBelow,
) {
  const step = ref<WordsStep>('hidden')
  const purpose = ref<WordsPurpose>('show')
  const shown = shallowRef<readonly string[]>([])
  const positions = shallowRef<readonly number[]>([])
  const entered = shallowRef<Readonly<Record<number, string>>>({})
  const wrong = shallowRef<readonly number[]>([])
  const notice = shallowRef<WordsNotice>(NO_NOTICE)
  const isBusy = ref(false)

  const report = (text: string): void => {
    notice.value = { text, isProblem: true }
  }

  /** Shows the kept words once the screen lock passed; `next` says what follows them. */
  async function open(next: WordsPurpose): Promise<void> {
    notice.value = NO_NOTICE
    const unlocked = await apis.words.checkScreenLock()
    if (!unlocked.ok) return report(WORDS.notShown(unlocked.error))
    const kept = await apis.identity.getWords()
    if (!kept.ok) return report(WORDS.notShown(kept.error))
    purpose.value = next
    shown.value = kept.value
    step.value = 'words'
  }

  /** Asks for three of the shown words, or of `words`, the words of an identity just created. */
  function startCheck(words?: readonly string[]): void {
    if (words !== undefined) shown.value = words
    purpose.value = 'check'
    notice.value = NO_NOTICE
    positions.value = pickPositions(draw)
    entered.value = {}
    wrong.value = []
    step.value = 'check'
  }

  function back(): void {
    wrong.value = []
    notice.value = NO_NOTICE
    step.value = 'words'
  }

  function hide(): void {
    step.value = 'hidden'
    shown.value = []
    positions.value = []
    entered.value = {}
    wrong.value = []
  }

  function setEntered(position: number, word: string): void {
    entered.value = { ...entered.value, [position]: word }
    wrong.value = wrong.value.filter((one) => one !== position)
  }

  const readAnswers = (): readonly WordAnswer[] =>
    positions.value.map((position) => ({
      position,
      word: normalizeWord(entered.value[position] ?? ''),
    }))

  /** Makes the backup when the three words are right; false with the wrong words marked or the problem said. */
  async function confirm(): Promise<boolean> {
    if (isBusy.value) return false
    const answers = readAnswers()
    wrong.value = findWrongPositions(shown.value, answers)
    if (wrong.value.length > 0) {
      report(WORDS.wrongWords)
      return false
    }
    isBusy.value = true
    try {
      const confirmed = await apis.identity.confirmWords(answers)
      if (!confirmed.ok) {
        report(WORDS.notChecked(confirmed.error))
        return false
      }
    } finally {
      isBusy.value = false
    }
    hide()
    notice.value = { text: WORDS.checked, isProblem: false }
    return true
  }

  async function share(words: readonly string[]): Promise<void> {
    const shared = await apis.words.share(formatRecoveryWords(words))
    notice.value = shared.ok ? NO_NOTICE : { text: WORDS.notHandedOff(shared.error), isProblem: true }
  }

  async function copy(words: readonly string[]): Promise<void> {
    const copied = await apis.words.copy(formatRecoveryWords(words))
    notice.value = copied.ok
      ? { text: WORDS.copied, isProblem: false }
      : { text: WORDS.notHandedOff(copied.error), isProblem: true }
  }

  return {
    step,
    purpose,
    shown,
    positions,
    entered,
    wrong,
    notice,
    isBusy,
    open,
    startCheck,
    back,
    hide,
    setEntered,
    confirm,
    share,
    copy,
  }
}
