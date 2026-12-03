import { describe, expect, it } from 'vitest'
import { getWidgetPluginId } from './widgetPlugin'

describe('the plugin of a widget', () => {
  it('is the part of the key before the first slash', () => {
    expect(getWidgetPluginId({ key: 'md.example.tags/chips/main' })).toBe('md.example.tags')
  })

  it('is the whole key when it holds no slash', () => {
    expect(getWidgetPluginId({ key: 'md.example.tags' })).toBe('md.example.tags')
  })

  it('is empty for an empty key', () => {
    expect(getWidgetPluginId({ key: '' })).toBe('')
  })
})
