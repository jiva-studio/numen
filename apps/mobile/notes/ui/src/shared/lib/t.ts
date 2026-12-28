import { createTranslator } from '@numen/ui'
import en from '../../../locales/en.json'

export const t = createTranslator({
  en,
  ...import.meta.glob<typeof en>('../../../locales/*.json', { eager: true, import: 'default' }),
})

export type TextKey = Parameters<typeof t>[0]

export const isTextKey = (key: string): key is TextKey => key in en
