import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import GroupHeading from './GroupHeading.vue'

it('is a heading of the second level with the title of the group', () => {
  const heading = mount(GroupHeading, { props: { title: 'Recent' } })
  expect(heading.element.tagName).toBe('H2')
  expect(heading.text()).toBe('Recent')
})
