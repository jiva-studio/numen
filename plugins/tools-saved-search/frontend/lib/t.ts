import { createErrorText, SEARCH_PROBLEM_TEXTS } from '@numen/plugin-sdk'
import { createTranslator } from '@numen/ui'
import en from '../../locales/en.json'

export const t = createTranslator({
  en,
  // Stryker disable next-line StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
  ...import.meta.glob<typeof en>('../../locales/*.json', { eager: true, import: 'default' }),
})

export const getErrorText = createErrorText(t, en)

const getSearchProblemText = createErrorText(
  createTranslator(SEARCH_PROBLEM_TEXTS),
  SEARCH_PROBLEM_TEXTS.en,
)

/** A problem as the plugin names it: a key of its own texts or of SEARCH_PROBLEM_TEXTS. */
export interface ProblemText {
  readonly message: string
  readonly params?: Readonly<Record<string, string>>
  readonly suggestion?: string
}

export function getProblemText({ message, params = {}, suggestion = '' }: ProblemText): string {
  const getText = Object.hasOwn(en, message) ? getErrorText : getSearchProblemText
  const problem = getText({ message, params })
  return suggestion === '' ? problem : t('problem.suggestion', { problem, suggestion })
}
