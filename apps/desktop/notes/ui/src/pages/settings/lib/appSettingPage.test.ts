import { describe, expect, it } from 'vitest'
import { getAppSettingPage } from './appSettingPage'

describe('the page of an app setting', () => {
  it.each([
    ['appearance.theme', 'appearance'],
    ['editor.fontSize', 'editor'],
    ['search.limit', 'search'],
    ['indexing.paused', 'system'],
    ['history.size', 'system'],
    ['history.mergeSeconds', 'system'],
    ['editorial', 'system'],
  ])('puts %s on %s', (key, page) => {
    expect(getAppSettingPage(key)).toBe(page)
  })
})
