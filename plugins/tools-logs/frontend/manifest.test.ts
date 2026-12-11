/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { LOGS_KIND, OPEN_LOGS_COMMAND } from './index'

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as {
  readonly contributes: {
    readonly tabKinds: readonly { readonly kind: string }[]
    readonly commands: readonly { readonly id: string }[]
  }
}

describe('the manifest', () => {
  it('declares the tab kind and command the frontend registers', () => {
    expect(manifest.contributes.tabKinds.map((one) => one.kind)).toStrictEqual([LOGS_KIND])
    expect(manifest.contributes.commands.map((one) => one.id)).toStrictEqual([OPEN_LOGS_COMMAND])
  })
})
