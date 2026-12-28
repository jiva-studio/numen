import { parseRecoveryWords } from '@/entities/identity'
import { t } from '@/shared/lib/t'

/** The count of the words typed so far, or the note that there are too many; empty for no word. */
export function getWordCountNote(text: string): string {
  const count = parseRecoveryWords(text).length
  if (count === 0) return ''
  return count > 12 ? t('identityRestore.wordsOverCount', { count }) : t('identityRestore.wordsSoFar', { count })
}
