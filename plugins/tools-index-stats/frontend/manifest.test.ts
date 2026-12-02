/// <reference types="node" />
/**
 * The manifest: the title bar view, the permissions to read the index and the vault, and no backend.
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { STATS_VIEW } from './index'

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as {
  readonly permissions: readonly string[]
  readonly contributes: {
    readonly slots: readonly { readonly slot: string; readonly view: string }[]
  }
  readonly backend?: unknown
  readonly services?: unknown
}

describe('the manifest', () => {
  it('declares the title bar view the frontend registers', () => {
    expect(manifest.contributes.slots.map((one) => [one.slot, one.view])).toStrictEqual([
      ['titleBar.status', STATS_VIEW],
    ])
  })

  it('reads the index through the host, with no backend and no service of its own', () => {
    expect(manifest.permissions).toStrictEqual(['index:read', 'vault:read'])
    expect(manifest.backend).toBeUndefined()
    expect(manifest.services).toBeUndefined()
  })
})
