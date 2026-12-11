/**
 * The tab kind the manifest declares for saved search notes is the one the frontend registers.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import type { WorkspaceHost } from '@numen/plugin-sdk'
import { createMockHostServices, createMockPluginContext } from '@numen/plugin-sdk/testing'
import { activate } from './index'

interface Manifest {
  readonly contributes: {
    readonly tabKinds?: readonly { readonly kind: string }[]
  }
}

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as Manifest

describe('the manifest of the saved search frontend', () => {
  it('declares the kind it registers', () => {
    const context = createMockPluginContext({ pluginId: 'md.numen.tools.saved.search' })
    const workspace = { files: { openAt: () => undefined } } as unknown as WorkspaceHost

    activate(context, createMockHostServices({ workspace }))

    expect(manifest.contributes.tabKinds?.map((one) => one.kind)).toStrictEqual(
      context.getRegisteredTabKinds().map((one) => one.kind),
    )
  })
})
