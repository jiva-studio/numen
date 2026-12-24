import { ref, shallowRef, type ShallowRef } from 'vue'
import { formatRecoveryWords, type IdentityApi } from '@/entities/identity'
import type { RecoveryWordsApi } from '@/shared/api/recoveryWords'
import { drawBelow } from '../api/random'
import { WORDS } from '../words'
import { useWordsCheck } from './useWordsCheck'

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

function createHandOff(api: RecoveryWordsApi, notice: ShallowRef<WordsNotice>) {
  return {
    async share(words: readonly string[]): Promise<void> {
      const shared = await api.share(formatRecoveryWords(words))
      notice.value = shared.ok ? NO_NOTICE : { text: WORDS.notHandedOff(shared.error), isProblem: true }
    },
    async copy(words: readonly string[]): Promise<void> {
      const copied = await api.copy(formatRecoveryWords(words))
      notice.value = copied.ok
        ? { text: WORDS.copied, isProblem: false }
        : { text: WORDS.notHandedOff(copied.error), isProblem: true }
    },
  }
}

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
  const notice = shallowRef<WordsNotice>(NO_NOTICE)
  const isBusy = ref(false)
  const check = useWordsCheck(draw)
  let hides = 0

  const report = (text: string): void => {
    notice.value = { text, isProblem: true }
  }

  /**
   * Shows the kept words once the screen lock passed, unless they were hidden meanwhile; a canceled screen lock changes
   * nothing. `next` says what follows the words.
   */
  async function open(next: WordsPurpose): Promise<void> {
    notice.value = NO_NOTICE
    const started = hides
    const unlocked = await apis.words.checkScreenLock()
    if (!unlocked.ok) return report(WORDS.notShown(unlocked.error))
    if (!unlocked.value) return
    const kept = await apis.identity.backup.getWords()
    if (started !== hides) return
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
    check.pick()
    step.value = 'check'
  }

  function hide(): void {
    // Stryker disable next-line AssignmentOperator: any step of the count tells an open that a hide came after it, down as well as up
    hides += 1
    notice.value = NO_NOTICE
    step.value = 'hidden'
    shown.value = []
    check.clear()
  }

  /** Makes the backup when the three words are right; false with the wrong words marked or the problem said. */
  async function confirm(): Promise<boolean> {
    if (isBusy.value) return false
    const answers = check.readRightAnswers(shown.value)
    if (answers === undefined) {
      report(WORDS.wrongWords)
      return false
    }
    isBusy.value = true
    const confirmed = await apis.identity.backup.confirmWords(answers).finally(() => {
      isBusy.value = false
    })
    if (!confirmed.ok) {
      report(WORDS.notChecked(confirmed.error))
      return false
    }
    hide()
    notice.value = { text: WORDS.checked, isProblem: false }
    return true
  }

  const actions = {
    open,
    startCheck,
    hide,
    confirm,
    /** Ends the shown words: the check of three of them follows when they were shown for it. */
    finish: (): void => {
      if (purpose.value === 'check') startCheck()
      else hide()
    },
    back: (): void => {
      notice.value = NO_NOTICE
      step.value = 'words'
    },
  }

  return { step, purpose, shown, notice, isBusy, check, handOff: createHandOff(apis.words, notice), actions }
}
