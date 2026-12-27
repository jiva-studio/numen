import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { chathistory, conversationview } from '@numen/plugin-sdk/contracts'

interface Manifest {
  readonly contributes: {
    readonly viewCapabilities: readonly string[]
    readonly slots: readonly { readonly slot: string; readonly values?: object }[]
  }
}

const { contributes } = JSON.parse(
  readFileSync(resolve(import.meta.dirname, '../manifest.json'), 'utf8'),
) as Manifest

describe('the manifest of the agent chat', () => {
  it('lists the conversation view other plugins mount', () => {
    expect(contributes.viewCapabilities).toStrictEqual([conversationview.CAPABILITY])
  })

  it('opens the results of a search in the saved chats', () => {
    const result = contributes.slots.find((one) => one.slot === 'palette.searchResult')

    expect(result?.values).toStrictEqual({
      plugin: chathistory.PLUGIN_ID,
      collection: chathistory.COLLECTION,
    })
  })
})
