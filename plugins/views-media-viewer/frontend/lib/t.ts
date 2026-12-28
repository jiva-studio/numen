import { createErrorText } from '@numen/plugin-sdk'
import { createTranslator } from '@numen/ui'
import en from '../../locales/en.json'

export const t = createTranslator({
  en,
  ...import.meta.glob<typeof en>('../../locales/*.json', { eager: true, import: 'default' }),
})

export const getErrorText = createErrorText(t, en)
