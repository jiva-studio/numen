/**
 * The search settings screen of the phone over its core held in memory: the switch "Semantic search", the recipes
 * the index keeps vectors of, and how far indexing the notes and indexing them by meaning are.
 */
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import { COMPUTE_CONNECTION, createSearchCore } from '@/shared/testing/searchCore'
import SearchSettings from './SearchSettings.vue'

const mounted: VueWrapper[] = []

async function openPage(options: Parameters<typeof createSearchCore>[0] = {}) {
  const core = createSearchCore(options)
  const page = mount(SearchSettings, {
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

describe('SearchSettings', () => {
  it('turns semantic search on through Numen Compute with the switch', async () => {
    const { core, page } = await openPage()
    expect(page.text()).toContain('Semantic search')
    expect(
      page.get('[data-testid="semantic-search"] [role="switch"]').attributes('aria-checked'),
    ).toBe('false')

    await page.get('[data-testid="semantic-search"] [role="switch"]').trigger('click')
    await flushPromises()

    expect(core.getSettings()).toMatchObject({
      enabled: true,
      connections: [{ connection: COMPUTE_CONNECTION }],
    })
    expect(
      page.get('[data-testid="semantic-search"] [role="switch"]').attributes('aria-checked'),
    ).toBe('true')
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
    expect(rows[0]?.element.tagName).not.toBe('BUTTON')

    await rows[1]?.trigger('click')
    await flushPromises()
    const remove = [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find(
      (one) => one.textContent?.trim() === 'Delete',
    )
    remove?.click()
    await flushPromises()

    expect(core.listRecipes()).toHaveLength(1)
    expect(page.findAll('[data-testid="vector-recipe"]')).toHaveLength(1)
  })

  it('says how far indexing by meaning is while semantic search is on', async () => {
    const { page } = await openPage({
      settings: { enabled: true },
      chunks: { vectorCount: 3, chunkCount: 10 },
    })

    expect(page.text()).toContain('Indexed by meaning: 3 of 10')
    expect(page.text()).not.toContain('Waiting to index notes.')
  })
})
