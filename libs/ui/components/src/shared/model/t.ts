import en from '../../../locales/en.json'
import { createTranslator } from './translator'

export const t = createTranslator({
  en,
  ...import.meta.glob<typeof en>('../../../locales/*.json', { eager: true, import: 'default' }),
})
