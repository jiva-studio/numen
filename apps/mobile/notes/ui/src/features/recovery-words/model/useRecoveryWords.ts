import { shallowRef } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import { formatRecoveryWords } from '@/entities/identity'
import type { RecoveryWordsApi, RecoveryWordsState } from '@/shared/api/recoveryWords'
import { WORDS } from '../words'

/** A line under the recovery words: a confirmation, or a problem. */
interface WordsNotice {
  readonly text: string
  readonly isProblem: boolean
}

const NO_NOTICE: WordsNotice = { text: '', isProblem: false }

/**
 * The recovery words the phone keeps behind its screen lock: whether it keeps them and whether the person saved them
 * outside the phone, the words while they are shown, and the share sheet and the clipboard to save them with. The
 * state is read once, when the composable is created.
 */
export function useRecoveryWords(api: RecoveryWordsApi) {
  const state = shallowRef<RecoveryWordsState>({ isKept: false, isSaved: false })
  const shown = shallowRef<readonly string[]>([])
  const notice = shallowRef<WordsNotice>(NO_NOTICE)
  let isChanged = false

  const report = (text: string): void => {
    notice.value = { text, isProblem: true }
  }

  runInBackground(
    api.getState().then((read) => {
      if (read.ok && !isChanged) state.value = read.value
    }),
    reportFailure,
  )

  /**
   * Keeps the words behind the screen lock; `isSaved` is whether the person saved them outside the phone. False when
   * the phone did not keep them, with the notice saying why.
   */
  async function save(words: readonly string[], isSaved: boolean): Promise<boolean> {
    const saved = await api.save(words, isSaved)
    if (!saved.ok) {
      report(WORDS.notKept(saved.error))
      return false
    }
    isChanged = true
    notice.value = NO_NOTICE
    state.value = { isKept: true, isSaved }
    return true
  }

  /** Shows the kept words once the screen lock passed. */
  async function show(): Promise<void> {
    notice.value = NO_NOTICE
    const read = await api.read()
    if (!read.ok) return report(WORDS.notShown(read.error))
    shown.value = read.value
  }

  /** Hides the shown words, and marks them saved when the person ticked that they did. */
  async function finish(isSaved: boolean): Promise<void> {
    shown.value = []
    notice.value = NO_NOTICE
    if (!isSaved || state.value.isSaved) return
    const marked = await api.markSaved()
    if (!marked.ok) return report(WORDS.notKept(marked.error))
    isChanged = true
    state.value = { isKept: state.value.isKept, isSaved: true }
  }

  async function share(words: readonly string[]): Promise<void> {
    const shared = await api.share(formatRecoveryWords(words))
    notice.value = shared.ok
      ? NO_NOTICE
      : { text: WORDS.notHandedOff(shared.error), isProblem: true }
  }

  async function copy(words: readonly string[]): Promise<void> {
    const copied = await api.copy(formatRecoveryWords(words))
    notice.value = copied.ok
      ? { text: WORDS.copied, isProblem: false }
      : { text: WORDS.notHandedOff(copied.error), isProblem: true }
  }

  return { state, shown, notice, save, show, finish, share, copy }
}
