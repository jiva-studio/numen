/**
 * The search settings screen of the phone over its core held in memory: the switch "Semantic search" and the recipes
 * the index keeps vectors of.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { COMPUTE_CONNECTION, createSearchCore } from '@/shared/testing/searchCore'
import SearchSettingsPage from './SearchSettingsPage.vue'

const mounted: VueWrapper[] = []

async function openPage(options: Parameters<typeof createSearchCore>[0] = {}) {
  const core = createSearchCore(options)
  const page = mount(SearchSettingsPage, {
    props: { api: createSearchSettingsApi(core.clients), timer: browserTimer },
    attachTo: document.body,
  })
  mounted.push(page)
  await flushPromises()
  return { core, page }
}

afterEach(() => {
  for (const page of mounted.splice(0)) page.unmount()
  document.body.innerHTML = ''
})

describe('SearchSettingsPage', () => {
  it('shows semantic search off by default', async () => {
    const { page } = await openPage()

    expect(page.get('h1').text()).toBe('Search')
    expect(page.text()).toContain('Semantic search')
    expect(page.get('[data-testid="semantic-search"]').attributes('aria-checked')).toBe('false')
  })

  it('turns semantic search on through Numen Compute with the switch', async () => {
    const { core, page } = await openPage()

    await page.get('[data-testid="semantic-search"]').trigger('click')
    await flushPromises()

    expect(core.getSettings()).toMatchObject({
      enabled: true,
      connections: [{ connection: COMPUTE_CONNECTION }],
    })
    expect(page.get('[data-testid="semantic-search"]').attributes('aria-checked')).toBe('true')
  })

  it('lists the stored vectors with the one in use first and deletes another', async () => {
    const { core, page } = await openPage()

    const rows = page.findAll('[data-testid="vector-recipe"]')
    expect(rows.map((row) => row.text())).toStrictEqual([
      expect.stringContaining('Numen Compute'),
      expect.stringContaining('Unnamed source'),
    ])
    expect(rows[0]?.text()).toContain('dimensions')
    expect(rows[0]?.text()).toContain('In use')
    expect(rows[0]?.find('[data-testid="delete-recipe"]').exists()).toBe(false)

    await page.get('[aria-label="Delete the vectors of Unnamed source"]').trigger('click')
    await flushPromises()

    expect(core.listRecipes()).toHaveLength(1)
    expect(page.findAll('[data-testid="vector-recipe"]')).toHaveLength(1)
  })
})
