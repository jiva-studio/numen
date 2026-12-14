import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { createManagedPlugins, type PluginReport } from '@numen/plugin-manager'
import { createMockListing, createMockReport } from '@numen/plugin-manager/testing'
import { asFailure, asValue, type Result } from '@numen/result'
import { usePluginReport } from './usePluginReport'

const settle = async (): Promise<void> => {
  await nextTick()
  await Promise.resolve()
}

const listPlugin = (id: string) =>
  createManagedPlugins([], [createMockListing(id, { isAvailable: true })], [])[0]

describe('the report of the plugin a page shows', () => {
  it('is read for the shown plugin, and an answer for the plugin shown before is dropped', async () => {
    const answers = new Map<string, (answer: Result<PluginReport, never>) => void>()
    const pluginId = ref('org.example.pdf')
    const scope = effectScope()
    const plugin = scope.run(() =>
      usePluginReport({
        getPluginId: () => pluginId.value,
        getPlugin: () => listPlugin(pluginId.value),
        getManager: () => ({
          getReport: (id) =>
            new Promise((resolve) => {
              answers.set(id, resolve)
            }),
        }),
      }),
    )

    pluginId.value = 'org.example.sync'
    await settle()
    answers.get('org.example.sync')?.(asValue(createMockReport({ checks: [] })))
    answers.get('org.example.pdf')?.(
      asValue(createMockReport({ checks: [{ id: 'license', status: 'pass', detail: 'MIT' }] })),
    )
    await settle()

    expect(plugin?.value?.id).toBe('org.example.sync')
    expect(plugin?.value?.report?.checks).toStrictEqual([])
    scope.stop()
  })

  it('is none while it is read and where the core cannot answer', async () => {
    let answer: (result: Result<PluginReport, never>) => void = () => undefined
    const failing = ref(false)
    const scope = effectScope()
    const plugin = scope.run(() =>
      usePluginReport({
        getPluginId: () => (failing.value ? 'org.example.notes' : 'org.example.sync'),
        getPlugin: () => listPlugin('org.example.sync'),
        getManager: () => ({
          getReport: (id) =>
            id === 'org.example.notes'
              ? Promise.resolve(asFailure({ error: 'unavailable', message: 'the core is closed' }))
              : new Promise((resolve) => {
                  answer = resolve
                }),
        }),
      }),
    )
    await settle()
    expect(plugin?.value?.report).toBeNull()

    answer(asValue(createMockReport()))
    await settle()
    expect(plugin?.value?.report?.checks.length).toBeGreaterThan(0)

    failing.value = true
    await settle()
    expect(plugin?.value?.report).toBeNull()
    scope.stop()
  })
})
