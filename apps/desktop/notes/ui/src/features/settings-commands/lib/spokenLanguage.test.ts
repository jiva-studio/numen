import { describe, expect, it } from 'vitest'
import { findSpokenLanguage } from './spokenLanguage'

const list = (...tags: string[]) => tags.map((value) => ({ value }))

describe('the first language of dictation', () => {
  it.each([
    ['pt-BR', list('en', 'pt', 'pt-BR'), 'pt-BR'],
    ['pt-br', list('en', 'pt', 'pt-BR'), 'pt-BR'],
    ['pt-AO', list('en', 'pt-BR', 'pt'), 'pt'],
    ['zh', list('en', 'zh-TW', 'zh-CN'), 'zh-TW'],
    ['ja-JP', list('de', 'en-GB', 'en'), 'en'],
    ['ja-JP', list('de'), undefined],
    ['', list('de', 'en'), 'en'],
  ])('is, for a device in %s', (device, options, expected) => {
    expect(findSpokenLanguage(device, options)).toBe(expected)
  })
})
