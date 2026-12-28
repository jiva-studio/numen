import { createErrorText, SEARCH_PROBLEM_TEXTS } from '@numen/plugin-sdk'
import { createTranslator } from '@numen/ui'
import en from '../../locales/en.json'
import ru from '../../locales/ru.json'

export const t = createTranslator({ en, ru })

export const getErrorText = createErrorText(t, en)

const getCoreText = createErrorText(createTranslator(SEARCH_PROBLEM_TEXTS), SEARCH_PROBLEM_TEXTS.en)

/** A problem as the plugin names it: a key of its own texts or of the texts of the core, or a sentence. */
export interface ProblemText {
  readonly message: string
  readonly params?: Readonly<Record<string, string>>
  readonly suggestion?: string
}

export function getProblemText({ message, params = {}, suggestion = '' }: ProblemText): string {
  const problem = getErrorText({ message: getCoreText({ message, params }), params })
  return suggestion === '' ? problem : t('problem.suggestion', { problem, suggestion })
}
