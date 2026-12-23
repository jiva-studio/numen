/**
 * The pages of the recovery words with a purchase that waits for them: the check that passed goes on with it, and leaving
 * the pages, or words that cannot be shown, drops it. Without such a purchase they are the steps of the Account page.
 */
import type { StorePurchaseState } from '@/features/store-purchase'
import type { SettingsNav } from './useSettingsNav'

const WORDS_PAGES: readonly string[] = ['words', 'check']

/** The steps of the Account page that open and leave the pages of the words. */
interface WordSteps {
  readonly openWords: () => Promise<void>
  readonly confirm: () => Promise<void>
  readonly leave: () => void
}

export function createPurchaseBackup(
  account: WordSteps,
  nav: SettingsNav,
  backup: Pick<StorePurchaseState['backup'], 'resume' | 'drop'>,
): WordSteps {
  const isOnWords = (): boolean => WORDS_PAGES.includes(nav.page.value)
  return {
    async openWords(): Promise<void> {
      await account.openWords()
      if (!isOnWords()) backup.drop()
    },
    async confirm(): Promise<void> {
      await account.confirm()
      if (!isOnWords()) await backup.resume()
    },
    leave(): void {
      if (isOnWords()) backup.drop()
      account.leave()
    },
  }
}
