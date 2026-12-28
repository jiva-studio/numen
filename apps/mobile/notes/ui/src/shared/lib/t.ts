import { createTranslator } from '@numen/ui'
import en from '../../../locales/en.json'
import ru from '../../../locales/ru.json'

export const t = createTranslator({ en, ru })

export type TextKey = Parameters<typeof t>[0]
