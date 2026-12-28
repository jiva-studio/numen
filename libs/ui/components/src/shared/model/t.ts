import en from '../../../locales/en.json'
import ru from '../../../locales/ru.json'
import { createTranslator } from './translator'

export const t = createTranslator({ en, ru })
