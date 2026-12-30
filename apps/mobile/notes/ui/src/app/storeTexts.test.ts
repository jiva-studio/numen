/** The texts of the phone name the store the phone uses, and no other one. */
import { afterEach, describe, expect, it } from 'vitest'
import { setLanguage } from '@numen/ui'
import { isTextKey, t } from '@/shared/lib/t'
import en from '../../locales/en.json'

const PARAMETER = /\{(\w+)\s*[,}]/g

const KEYS = Object.keys(en).filter(isTextKey)

/** Every text of the language on a phone of the store, over a subscription bought there. */
function listTexts(language: string, store: string): string[] {
  setLanguage(language)
  const known = { store, role: 'owner', isChargedByAppStore: String(store === 'appStore') }
  return KEYS.map((key) => {
    const names = [...en[key].matchAll(PARAMETER)].map(([, name = '']) => name)
    return t(key, { ...Object.fromEntries(names.map((name) => [name, 1] as const)), ...known })
  })
}

afterEach(() => setLanguage('en'))

describe.each(['en', 'ru'])('the texts in %s', (language) => {
  it.each([
    ['appStore', /google|play store|play маркет|android/i],
    ['googlePlay', /apple|app store|iphone/i],
  ])('on a phone of %s name no other store', (store, other) => {
    expect(listTexts(language, store).filter((text) => other.test(text))).toEqual([])
  })
})
