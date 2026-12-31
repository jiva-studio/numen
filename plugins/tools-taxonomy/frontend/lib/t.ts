import { createErrorText } from '@numen/plugin-sdk'
import { createTranslator } from '@numen/ui'
import en from '../../locales/en.json'
import type { SetTagsResult } from '../types'

export const t = createTranslator({
  en,
  // Stryker disable next-line StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
  ...import.meta.glob<typeof en>('../../locales/*.json', { eager: true, import: 'default' }),
})

export const getErrorText = createErrorText(t, en)

export function getTagWriteError({ notes }: SetTagsResult): string {
  return notes
    .flatMap(({ path, error }) => (error ? [`${path}: ${getErrorText({ message: error })}`] : []))
    .join('; ')
}
