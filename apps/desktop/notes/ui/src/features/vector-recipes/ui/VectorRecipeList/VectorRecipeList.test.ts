/** The block of stored vectors on the Search page of the settings, in jsdom, with invented recipes. */
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VectorRecipe } from '../../lib/types'
import VectorRecipeList from './VectorRecipeList.vue'

const RECIPES: readonly VectorRecipe[] = [
  { recipe: 'wide', name: 'Wide model', width: 1024, size: 419_430_400, isCurrent: false },
  { recipe: 'small', name: 'Small model', width: 384, size: 157_286_400, isCurrent: true },
]

const mountList = (
  props: Partial<{ recipes: readonly VectorRecipe[]; deleting: string; problem: string }> = {},
) =>
  mount(VectorRecipeList, {
    props: { recipes: RECIPES, deleting: '', problem: '', ...props },
  })

describe('VectorRecipeList', () => {
  it('says which recipe search uses and offers to delete the others', async () => {
    const wrapper = mountList()

    const buttons = wrapper.findAll('button[aria-label^="Delete"]')
    expect(buttons.map((one) => one.attributes('aria-label'))).toEqual([
      'Delete the vectors of Wide model',
    ])
    expect(wrapper.text()).toContain('In use')
    await buttons[0]?.trigger('click')
    expect(wrapper.emitted('delete')).toEqual([['wide']])
  })

  it('holds every button while a recipe is deleted', () => {
    const wrapper = mountList({
      deleting: 'wide',
      recipes: [
        ...RECIPES,
        { recipe: 'old', name: 'Old model', width: 768, size: 314_572_800, isCurrent: false },
      ],
    })

    const button = wrapper.get('button[aria-label="Delete the vectors of Wide model"]')
    expect(button.attributes('disabled')).toBeDefined()
    expect(button.text()).toBe('Deleting…')
    expect(
      wrapper.get('button[aria-label="Delete the vectors of Old model"]').attributes('disabled'),
    ).toBeDefined()
  })

  it('draws nothing while the index keeps no vectors', () => {
    expect(mountList({ recipes: [] }).html()).toBe('<!--v-if-->')
  })

  it('shows a refusal', () => {
    const wrapper = mountList({ problem: 'Search uses these vectors now.' })

    expect(wrapper.get('[role="alert"]').text()).toBe('Search uses these vectors now.')
  })
})
