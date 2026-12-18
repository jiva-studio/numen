export type DictationLanguage = 'auto' | 'ru'

export function readDictationLanguage(value: string | null): DictationLanguage {
  return value === 'ru' ? 'ru' : 'auto'
}
