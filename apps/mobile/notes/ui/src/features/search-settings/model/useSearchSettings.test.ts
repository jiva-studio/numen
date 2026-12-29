/**
 * The search settings of the phone over the real clients of the core: the plugin of semantic search found by its
 * capability, turned on through the connection to Numen Compute and off again, and the recipes the index keeps.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { WIRE_ERROR_CODE } from '@numen/core-client'
import { browserTimer } from '@numen/mobile-ui'
import {
  COMPUTE_CONNECTION,
  CURRENT_RECIPE,
  OLD_RECIPE,
  SEARCH_PLUGIN,
  createScriptedSearchClients,
  createSettingsAnswer,
  type SearchAnswer,
  type SearchAnswers,
} from '@/shared/testing/searchWire'
import { createSearchSettingsApi } from '@/entities/semantic-search'
import type { ActionFailure } from '@/shared/lib/actionFailure'
import { useSearchSettings } from './useSearchSettings'

const scopes: ReturnType<typeof effectScope>[] = []

const createRecorder = () => ({
  writeSettings: vi.fn<SearchAnswer<'writeSettings'>>(() => ({})),
  listRows: vi.fn<SearchAnswer<'listRows'>>(() => ({
    rows: [{ connectionId: COMPUTE_CONNECTION, connectionName: 'Numen Compute' }],
  })),
  listVectorRecipes: vi.fn<SearchAnswer<'listVectorRecipes'>>(() => ({
    recipes: [CURRENT_RECIPE, OLD_RECIPE],
  })),
  deleteVectorRecipe: vi.fn<SearchAnswer<'deleteVectorRecipe'>>(() => ({})),
})

const getSentSettings = ({ writeSettings }: ReturnType<typeof createRecorder>) =>
  writeSettings.mock.calls.map(([sent]) =>
    sent.settings.map(({ keyPath, value }) => [keyPath, JSON.parse(value) as unknown]),
  )

async function openSearchSettings(answers: Pick<SearchAnswers, 'getSettings'> = {}) {
  const core = createRecorder()
  const scope = effectScope()
  scopes.push(scope)
  const failures: ActionFailure[] = []
  const page = scope.run(() =>
    useSearchSettings(
      createSearchSettingsApi(createScriptedSearchClients({ ...core, ...answers })),
      browserTimer,
      undefined,
      (failure) => failures.push(failure),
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

    expect(page.search.value).toStrictEqual({
      pluginId: SEARCH_PLUGIN,
      isOn: false,
      source: 'connection',
    })
  })

  it('turns semantic search on with the model on the phone and no connection', async () => {
    const { core, page } = await openSearchSettings({
      getSettings: () => createSettingsAnswer({ source: 'local' }),
    })

    await page.switches.setOn(true)

    expect(core.listRows).not.toHaveBeenCalled()
    expect(getSentSettings(core)).toStrictEqual([[[[SEARCH_PLUGIN, 'enabled'], true]]])
  })

  it('writes the model on the phone as the source', async () => {
    const { core, page } = await openSearchSettings()

    await page.switches.setSource('local')

    expect(getSentSettings(core)).toStrictEqual([[[[SEARCH_PLUGIN, 'source'], 'local']]])
    expect(page.search.value?.source).toBe('local')
  })

  it('writes the connection to Numen Compute with the source', async () => {
    const { core, page } = await openSearchSettings({
      getSettings: () => createSettingsAnswer({ source: 'local' }),
    })

    await page.switches.setSource('connection')

    expect(getSentSettings(core)).toStrictEqual([
      [
        [[SEARCH_PLUGIN, 'source'], 'connection'],
        [[SEARCH_PLUGIN, 'connections'], [{ connection: COMPUTE_CONNECTION }]],
      ],
    ])
  })

  it('reads semantic search on where its plugin is enabled', async () => {
    const { page } = await openSearchSettings({
      getSettings: () => createSettingsAnswer({ enabled: true }),
    })

    expect(page.search.value?.isOn).toBe(true)
  })

  it('turns semantic search on through the connection to Numen Compute', async () => {
    const { core, page } = await openSearchSettings()

    await page.switches.setOn(true)

    expect(core.listRows.mock.calls.map(([sent]) => sent.operation)).toStrictEqual(['llm.embed'])
    expect(getSentSettings(core)).toStrictEqual([
      [
        [[SEARCH_PLUGIN, 'enabled'], true],
        [[SEARCH_PLUGIN, 'source'], 'connection'],
        [[SEARCH_PLUGIN, 'connections'], [{ connection: COMPUTE_CONNECTION }]],
      ],
    ])
    expect(page.search.value?.isOn).toBe(true)
    expect(page.problem.value).toBe('')
  })

  it('writes nothing and says why when Numen Compute is not signed in', async () => {
    const { core, page, failures } = await openSearchSettings()
    core.listRows.mockReturnValue({ rows: [] })

    await page.switches.setOn(true)

    expect(core.writeSettings).not.toHaveBeenCalled()
    expect(page.search.value?.isOn).toBe(false)
    expect(page.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Semantic search not turned on', reason: 'Semantic search is not signed in' },
    ])
  })

  it('turns semantic search off by switching its plugin off', async () => {
    const { core, page } = await openSearchSettings({
      getSettings: () => createSettingsAnswer({ enabled: true, source: 'connection' }),
    })

    await page.switches.setOn(false)

    expect(getSentSettings(core)).toStrictEqual([[[[SEARCH_PLUGIN, 'enabled'], false]]])
    expect(page.search.value?.isOn).toBe(false)
  })

  it('shows the vectors once background indexing creates them', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { core, page } = await openSearchSettings()
    core.listVectorRecipes.mockReturnValue({ recipes: [] })

    await page.switches.setOn(true)
    expect(page.recipes.value).toStrictEqual([])
    expect(vi.getTimerCount()).toBe(1)

    core.listVectorRecipes.mockReturnValue({ recipes: [CURRENT_RECIPE] })
    await vi.runOnlyPendingTimersAsync()
    await flushPromises()
    expect(page.recipes.value.map((row) => row.recipe)).toStrictEqual([CURRENT_RECIPE.recipe])
    expect(vi.getTimerCount()).toBe(0)
  })

  it('lists the recipes of the index', async () => {
    const { page } = await openSearchSettings()

    expect(page.recipes.value.map((one) => one.recipe)).toStrictEqual([
      CURRENT_RECIPE.recipe,
      OLD_RECIPE.recipe,
    ])
  })

  it('deletes a recipe search does not use and lists the rest', async () => {
    const { core, page } = await openSearchSettings()
    core.deleteVectorRecipe.mockImplementation(() => {
      core.listVectorRecipes.mockReturnValue({ recipes: [CURRENT_RECIPE] })
      return {}
    })

    await page.remove(OLD_RECIPE.recipe)

    expect(core.deleteVectorRecipe.mock.calls.map(([sent]) => sent.recipe)).toStrictEqual([
      OLD_RECIPE.recipe,
    ])
    expect(page.recipes.value.map((one) => one.recipe)).toStrictEqual([CURRENT_RECIPE.recipe])
    expect(page.deleting.value).toBe('')
  })

  it('says why the recipe search uses is not deleted', async () => {
    const { core, page, failures } = await openSearchSettings()
    core.deleteVectorRecipe.mockReturnValue({ error: WIRE_ERROR_CODE.RECIPE_IN_USE })

    await page.remove(CURRENT_RECIPE.recipe)

    expect(page.recipes.value).toHaveLength(2)
    expect(page.problem.value).toBe('')
    expect(failures).toStrictEqual([
      { title: 'Stored vectors not deleted', reason: 'Search uses these vectors now' },
    ])
  })
})
