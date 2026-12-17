import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { AVATAR, VIEWS } from '../../fixtures/bar'
import ViewCapsule from './ViewCapsule.vue'

const mountCapsule = (modelValue = 'list') =>
  mount(ViewCapsule, { props: { views: VIEWS, avatar: AVATAR, label: 'Views', modelValue } })

describe('the capsule of views', () => {
  it('is navigation named by its label', () => {
    expect(mountCapsule().get('nav').attributes('aria-label')).toBe('Views')
  })

  it('marks the view in force as the current page, and only that one', () => {
    const capsule = mountCapsule('list')
    const current = capsule.findAll('[aria-current="page"]')
    expect(current.map((one) => one.attributes('aria-label'))).toEqual(['List'])
  })

  it('puts a view in force when it is tapped', async () => {
    const capsule = mountCapsule('list')
    await capsule.get('[aria-label="Chats"]').trigger('click')
    expect(capsule.emitted('update:modelValue')).toEqual([['chats']])
  })

  it('opens what the avatar stands for and changes no view', async () => {
    const capsule = mountCapsule()
    await capsule.get('[aria-label="Garden, switch"]').trigger('click')
    expect(capsule.emitted('open')).toHaveLength(1)
    expect(capsule.emitted('update:modelValue')).toBeUndefined()
  })

  it('draws no marker for a view in force that is none of its views', () => {
    const capsule = mountCapsule('elsewhere')
    expect(capsule.find('.view-capsule__marker').exists()).toBe(false)
    expect(capsule.findAll('[aria-current="page"]')).toHaveLength(0)
  })
})
