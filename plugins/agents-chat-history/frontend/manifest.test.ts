import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { expect, it } from 'vitest'
import { chathistory } from '@numen/plugin-sdk/contracts'

const manifest = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as { readonly id: string; readonly services: readonly string[] }

it('has the id and the service other plugins call', () => {
  expect(manifest.id).toBe(chathistory.PLUGIN_ID)
  expect(manifest.services).toContain(chathistory.PLUGIN_ID)
})
