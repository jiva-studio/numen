import { describe, expect, it } from 'vitest'
import { findSpokenLanguage } from './spokenLanguage'

describe('the first language of dictation', () => {
  it.each([
    ['pt-BR', ['en', 'pt', 'pt-BR'], 'pt-BR'],
    ['pt-br', ['en', 'pt', 'pt-BR'], 'pt-BR'],
    ['pt-AO', ['en', 'pt-BR', 'pt'], 'pt'],
    ['zh', ['en', 'zh-TW', 'zh-CN'], 'zh-TW'],
    ['ja-JP', ['de', 'en-GB', 'en'], 'en'],
    ['ja-JP', ['de'], undefined],
    ['', ['de', 'en'], 'en'],
  ])('is, for a device in %s', (device, tags, expected) => {
    expect(findSpokenLanguage(device, tags)).toBe(expected)
  })
})
