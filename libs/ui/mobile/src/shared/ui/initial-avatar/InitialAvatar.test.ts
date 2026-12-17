import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import InitialAvatar from './InitialAvatar.vue'

describe('an avatar', () => {
  it('shows its initial', () => {
    expect(mount(InitialAvatar, { props: { initial: 'G', hue: 4 } }).text()).toBe('G')
  })

  it('is hidden from a screen reader, which hears the name of what holds it', () => {
    expect(
      mount(InitialAvatar, { props: { initial: 'G', hue: 4 } }).attributes('aria-hidden'),
    ).toBe('true')
  })
})
