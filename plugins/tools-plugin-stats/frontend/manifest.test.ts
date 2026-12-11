/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { PLUGINS_VIEW } from './index'

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as {
  readonly contributes: {
    readonly slots: readonly { readonly slot: string; readonly view: string }[]
  }
}

describe('the manifest', () => {
  it('declares the title bar view the frontend registers', () => {
    expect(manifest.contributes.slots.map((one) => [one.slot, one.view])).toStrictEqual([
      ['titleBar.status', PLUGINS_VIEW],
    ])
  })
})
