import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import FieldMessage from './FieldMessage.vue'

describe('a field message', () => {
  it('reports progress, announces a correction and clears the message', async () => {
    const message = mount(FieldMessage, { props: { text: '8 of 12 words', isError: false } })
    expect(message.get('[role="status"]').text()).toBe('8 of 12 words')
    await message.setProps({ text: 'Remove one word', isError: true })
    expect(message.get('[role="alert"]').text()).toBe('Remove one word')
    await message.setProps({ text: '' })
    expect(message.find('p').exists()).toBe(false)
  })
})
