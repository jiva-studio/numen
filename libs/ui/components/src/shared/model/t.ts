import en from '../../../locales/en.json'
import { createTranslator } from './translator'

export const t = createTranslator({
  en,
  // Stryker disable next-line StringLiteral,BooleanLiteral,ObjectLiteral: Vite requires literal glob arguments
  ...import.meta.glob<typeof en>('../../../locales/*.json', { eager: true, import: 'default' }),
})
