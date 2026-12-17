import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import MessageBubble from './MessageBubble.vue'

it('shows what the person said', () => {
  expect(mount(MessageBubble, { slots: { default: 'What goes out in March?' } }).text()).toBe(
    'What goes out in March?',
  )
})
