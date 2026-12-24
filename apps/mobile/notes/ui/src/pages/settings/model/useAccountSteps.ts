/**
 * The pages of the identity under its own, over the identity and its recovery words: the new words (`create`), the
 * kept ones (`words`), the check of three of them (`check`) and the restore from the 12 words (`restore`). The action
 * a page floats beside Back moves to the page that follows, or back once the step is done. A purchase that waits for the
 * check of the words (`backup`) goes on after it.
 */
import { computed } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { StorePurchaseState } from '@/features/store-purchase'
import { createPurchaseBackup } from './purchaseBackup'
import type { SettingsNav } from './useSettingsNav'
import type { SyncState } from './useSyncPage'

export function useAccountSteps(
  sync: SyncState,
  nav: SettingsNav,
  backup: StorePurchaseState['backup'],
) {
  const { recoveryWords, create, steps } = sync
  const words = computed(() => (nav.page.value === 'create' ? create.words.value : recoveryWords.shown.value))

  async function startCreate(): Promise<void> {
    await steps.startCreate()
    if (sync.stage.value === 'create') nav.open('create')
  }

  /** Opens the restore; over an identity without backup, only once the person agreed to replace it. */
  function startRestore(isReplaceAgreed = false): void {
    if (isReplaceAgreed) steps.confirmReplace()
    else steps.startRestore()
    if (sync.stage.value === 'restore') nav.open('restore')
  }

  /** Opens the kept words, or the Account page, which says why they cannot be shown. */
  async function openWords(): Promise<void> {
    await recoveryWords.actions.open('check')
    if (recoveryWords.step.value === 'words') nav.open('words')
    else if (recoveryWords.notice.value.isProblem) nav.open('account')
  }

  async function confirm(): Promise<void> {
    const page = nav.page.value
    if (page === 'create') {
      await steps.finishCreate()
      if (sync.stage.value === 'identity') nav.replace('check')
    } else if (page === 'words') {
      recoveryWords.actions.finish()
      nav.replace('check')
    } else if (page === 'check') {
      await steps.confirmWords()
      if (sync.phoneIdentity.value?.isBackedUp === true) nav.back()
    } else if (page === 'restore') {
      await steps.finishRestore()
      if (sync.stage.value === 'identity') nav.back()
    }
  }

  /** Ends the step of the page in front as Back leaves it. */
  function leave(): void {
    const page = nav.page.value
    if (page === 'restore') runInBackground(steps.cancelRestore(), reportFailure)
    if (page === 'words' || page === 'check') recoveryWords.actions.hide()
    if (page === 'create') create.clear()
  }

  const wordSteps = createPurchaseBackup({ openWords, confirm, leave }, nav, backup)

  return {
    words,
    startCreate,
    startRestore,
    showWords: (): void => runInBackground(wordSteps.openWords(), reportFailure),
    confirm: wordSteps.confirm,
    leave: wordSteps.leave,
    share: (): Promise<void> => recoveryWords.handOff.share(words.value),
    copy: (): Promise<void> => recoveryWords.handOff.copy(words.value),
  }
}
