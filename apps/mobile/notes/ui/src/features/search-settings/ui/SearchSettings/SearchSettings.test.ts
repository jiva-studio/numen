/**
 * The search settings screen of the phone over the real clients of the core: the switch "Semantic search", the recipes
 * the index keeps vectors of, and how far indexing the notes and indexing them by meaning are.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import {
  COMPUTE_CONNECTION,
  CURRENT_RECIPE,
  INDEX_STATS,
  OLD_RECIPE,
  createScriptedSearchClients,
  createSettingsAnswer,
  type SearchAnswer,
  type SearchAnswers,
} from '@/shared/testing/searchWire'
import SearchSettings from './SearchSettings.vue'

const mounted: VueWrapper[] = []

async function openPage(answers: SearchAnswers = {}) {
  const page = mount(SearchSettings, {
    props: { api: createSearchSettingsApi(createScriptedSearchClients(answers)), timer: browserTimer },
    attachTo: document.body,
  })
  mounted.push(page)
  await flushPromises()
  return page
}

afterEach(() => {
  for (const page of mounted.splice(0)) page.unmount()
  document.body.innerHTML = ''
})

describe('SearchSettings', () => {
  it('turns semantic search on through Numen Compute with the switch', async () => {
    const writeSettings = vi.fn<SearchAnswer<'writeSettings'>>(() => ({}))
    const page = await openPage({ writeSettings })
    expect(page.text()).toContain('Semantic search')
    expect(
      page.get('[data-testid="semantic-search"] [role="switch"]').attributes('aria-checked'),
    ).toBe('false')

    await page.get('[data-testid="semantic-search"] [role="switch"]').trigger('click')
    await flushPromises()

    expect(writeSettings.mock.calls[0]?.[0].settings.map((one) => one.value)).toStrictEqual([
      'true',
      '"connection"',
      JSON.stringify([{ connection: COMPUTE_CONNECTION }]),
    ])
    expect(
      page.get('[data-testid="semantic-search"] [role="switch"]').attributes('aria-checked'),
    ).toBe('true')
  })

  it('lists the stored vectors with the one in use first and deletes another', async () => {
    const listVectorRecipes = vi.fn<SearchAnswer<'listVectorRecipes'>>(() => ({
      recipes: [OLD_RECIPE, CURRENT_RECIPE],
    }))
    const deleteVectorRecipe = vi.fn<SearchAnswer<'deleteVectorRecipe'>>(() => {
      listVectorRecipes.mockReturnValue({ recipes: [CURRENT_RECIPE] })
      return {}
    })
    const page = await openPage({ listVectorRecipes, deleteVectorRecipe })

    const rows = page.findAll('[data-testid="vector-recipe"]')
    expect(rows.map((row) => row.text())).toStrictEqual([
      expect.stringContaining('Numen Compute'),
      expect.stringContaining('Unnamed source'),
    ])
    expect(rows[0]?.text()).toContain('dimensions')
    expect(rows[0]?.text()).not.toContain('In use')
    expect(rows[0]?.element.tagName).not.toBe('BUTTON')

    await rows[1]?.trigger('click')
    await flushPromises()
    const remove = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
      (one) => one.textContent?.trim() === 'Delete',
    )
    remove?.click()
    await flushPromises()

    expect(deleteVectorRecipe.mock.calls.map(([sent]) => sent.recipe)).toStrictEqual([
      OLD_RECIPE.recipe,
    ])
    expect(page.findAll('[data-testid="vector-recipe"]')).toHaveLength(1)
  })

  it('says in the stored vectors how far indexing by meaning is while semantic search is on', async () => {
    const page = await openPage({
      getSettings: () => createSettingsAnswer({ enabled: true }),
      getIndexStats: () => ({ ...INDEX_STATS, vectorCount: 3n, chunkCount: 10n }),
    })

    expect(page.get('[data-testid="vector-recipe"]').text()).toContain('Indexed by meaning: 3 of 10')
    expect(page.get('[data-testid="semantic-search"]').text()).toBe('Semantic search')
  })

  it('opens no choice of source while the switch is being written', async () => {
    let finishWrite = (): void => undefined
    const writeSettings = vi.fn<SearchAnswer<'writeSettings'>>(
      () =>
        new Promise((resolve) => {
          finishWrite = () => resolve({})
        }),
    )
    const page = await openPage({ writeSettings })

    await page.get('[data-testid="semantic-search"] [role="switch"]').trigger('click')
    await flushPromises()
    await page.get('[data-testid="search-source"]').trigger('click')
    await flushPromises()

    expect(document.querySelector('[role="dialog"]')).toBeNull()

    finishWrite()
    await flushPromises()
    await page.get('[data-testid="search-source"]').trigger('click')
    await flushPromises()

    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  })
})
