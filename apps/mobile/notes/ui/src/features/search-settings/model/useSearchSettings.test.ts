/**
 * The search settings of the phone over its core held in memory: the plugin of semantic search found by its
 * capability, turned on through the connection to Numen Compute and off again, and the recipes the index keeps.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { browserTimer } from '@numen/mobile-ui'
import {
  COMPUTE_CONNECTION,
  CURRENT_RECIPE,
  OLD_RECIPE,
  SEARCH_PLUGIN,
  createSearchCore,
} from '@/shared/testing/searchCore'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useSearchSettings } from './useSearchSettings'

const scopes: ReturnType<typeof effectScope>[] = []

async function openSearchSettings(options: Parameters<typeof createSearchCore>[0] = {}) {
  const core = createSearchCore(options)
  const scope = effectScope()
  scopes.push(scope)
  const failures: ActionFailure[] = []
  const page = scope.run(() =>
    useSearchSettings(createSearchSettingsApi(core.clients), browserTimer, undefined, (failure) =>
      failures.push(failure),
    ),
  )
  if (page === undefined) throw new Error('the scope ran nothing')
  await flushPromises()
  return { core, page, failures }
}

afterEach(() => {
  for (const scope of scopes.splice(0)) scope.stop()
  vi.useRealTimers()
})

describe('useSearchSettings', () => {
  it('finds semantic search off by default', async () => {
    const { page } = await openSearchSettings()

    expect(page.search.value).toStrictEqual({ pluginId: SEARCH_PLUGIN, isOn: false })
  })

  it('reads semantic search on where its plugin is enabled', async () => {
    const { page } = await openSearchSettings({ settings: { enabled: true } })

    expect(page.search.value?.isOn).toBe(true)
  })

  it('turns semantic search on through the connection to Numen Compute', async () => {
    const { core, page } = await openSearchSettings()

    await page.setOn(true)

    expect(core.getSettings()).toStrictEqual({
      enabled: true,
      source: 'connection',
      connections: [{ connection: COMPUTE_CONNECTION }],
    })
    expect(page.search.value?.isOn).toBe(true)
    expect(page.problem.value).toBe('')
  })

  it('writes nothing and says why when Numen Compute is not signed in', async () => {
    const { core, page, failures } = await openSearchSettings({ hasIdentity: false })

    await page.setOn(true)

    expect(core.getSettings()).toStrictEqual({})
    expect(page.search.value?.isOn).toBe(false)
    expect(page.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Semantic search not turned on', reason: 'Semantic search is not signed in' },
    ])
  })

  it('turns semantic search off by switching its plugin off', async () => {
    const { core, page } = await openSearchSettings({
      settings: { enabled: true, source: 'connection' },
    })

    await page.setOn(false)

    expect(core.getSettings()).toStrictEqual({ enabled: false, source: 'connection' })
    expect(page.search.value?.isOn).toBe(false)
  })

  it('shows the vectors once background indexing creates them', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { core, page } = await openSearchSettings({ hasRecipes: false })

    await page.setOn(true)
    expect(page.recipes.value).toStrictEqual([])
    expect(vi.getTimerCount()).toBe(1)

    core.addCurrentRecipe()
    await vi.runOnlyPendingTimersAsync()
    await flushPromises()
    expect(page.recipes.value.map((row) => row.recipe)).toStrictEqual([CURRENT_RECIPE])
    expect(vi.getTimerCount()).toBe(0)
  })

  it('lists the recipes of the index', async () => {
    const { page } = await openSearchSettings()

    expect(page.recipes.value.map((one) => one.recipe)).toStrictEqual([CURRENT_RECIPE, OLD_RECIPE])
  })

  it('deletes a recipe search does not use and lists the rest', async () => {
    const { core, page } = await openSearchSettings()

    await page.remove(OLD_RECIPE)

    expect(core.listRecipes()).toStrictEqual([CURRENT_RECIPE])
    expect(page.recipes.value.map((one) => one.recipe)).toStrictEqual([CURRENT_RECIPE])
    expect(page.deleting.value).toBe('')
  })

  it('keeps the recipe search uses and says why', async () => {
    const { core, page, failures } = await openSearchSettings()

    await page.remove(CURRENT_RECIPE)

    expect(core.listRecipes()).toStrictEqual([CURRENT_RECIPE, OLD_RECIPE])
    expect(page.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Stored vectors not deleted', reason: 'Search uses these vectors now' },
    ])
  })
})
