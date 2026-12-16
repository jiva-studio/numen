import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { createManagedPlugins, type PluginAudit } from '@numen/plugin-manager'
import { createMockAudit, createMockListing } from '@numen/plugin-manager/testing'
import { asFailure, asValue, type Result } from '@numen/result'
import { usePluginAudits } from './usePluginAudits'

const settle = async (): Promise<void> => {
  await nextTick()
  await Promise.resolve()
}

describe('the code audits of the plugin a page shows', () => {
  it('are read for the shown plugin, and an answer for the plugin shown before is dropped', async () => {
    const answers = new Map<string, (answer: Result<readonly PluginAudit[], never>) => void>()
    const pluginId = ref('org.example.pdf')
    const scope = effectScope()
    const plugin = scope.run(() =>
      usePluginAudits({
        getPluginId: () => pluginId.value,
        getPlugin: () =>
          createManagedPlugins(
            [],
            [createMockListing(pluginId.value, { isAvailable: true })],
            [],
          )[0],
        getManager: () => ({
          getAudits: (id) =>
            new Promise((resolve) => {
              answers.set(id, resolve)
            }),
        }),
      }),
    )

    pluginId.value = 'org.example.clipper'
    await settle()
    answers.get('org.example.clipper')?.(asValue([createMockAudit('2.0.0')]))
    answers.get('org.example.pdf')?.(asValue([createMockAudit('1.0.0')]))
    await settle()

    expect(plugin?.value?.id).toBe('org.example.clipper')
    expect(plugin?.value?.audits?.map((one) => one.version)).toStrictEqual(['2.0.0'])
    scope.stop()
  })
})

describe('the code audits of a plugin the core cannot read', () => {
  it('are marked unavailable rather than shown as none recorded', async () => {
    const scope = effectScope()
    const plugin = scope.run(() =>
      usePluginAudits({
        getPluginId: () => 'org.example.pdf',
        getPlugin: () =>
          createManagedPlugins(
            [],
            [createMockListing('org.example.pdf', { isAvailable: true })],
            [],
          )[0],
        getManager: () => ({
          getAudits: () =>
            Promise.resolve(asFailure({ error: 'unavailable', message: 'the core is closed' })),
        }),
      }),
    )

    await settle()

    expect(plugin?.value?.isAuditUnavailable).toBe(true)
    expect(plugin?.value?.audits).toStrictEqual([])
    scope.stop()
  })
})
