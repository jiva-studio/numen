import { createTranslator } from '@numen/ui'
import en from '../../../locales/en.json'

export const t = createTranslator({
  en,
  // Stryker disable next-line all: Vite requires literals
  ...import.meta.glob<typeof en>('../../../locales/*.json', { eager: true, import: 'default' }),
})
