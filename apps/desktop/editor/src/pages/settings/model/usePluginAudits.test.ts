import { describe, expect, it } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import type { PluginAudit } from '@numen/plugin-manager'
import { createMockAudit } from '@numen/plugin-manager/testing'
import { usePluginAudits } from './usePluginAudits'

const settle = async (): Promise<void> => {
  await nextTick()
  await Promise.resolve()
}

describe('the code audits of the plugin a page shows', () => {
  it('are read for the shown plugin, and an answer for the plugin shown before is dropped', async () => {
    const answers = new Map<string, (audits: readonly PluginAudit[]) => void>()
    const pluginId = ref('org.example.pdf')
    const scope = effectScope()
    const audits = scope.run(() =>
      usePluginAudits(
        () => pluginId.value,
        (id) =>
          new Promise((resolve) => {
            answers.set(id, resolve)
          }),
      ),
    )

    pluginId.value = 'org.example.clipper'
    await settle()
    answers.get('org.example.clipper')?.([createMockAudit('2.0.0')])
    answers.get('org.example.pdf')?.([createMockAudit('1.0.0')])
    await settle()

    expect(audits?.value.map((one) => one.version)).toStrictEqual(['2.0.0'])
    scope.stop()
  })
})
