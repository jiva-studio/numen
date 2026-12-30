import { describe, expect, it } from 'vitest'
import { shallowRef } from 'vue'
import type { Vault } from '../lib/vault'
import { createRenameFollower } from './createRenameFollower'

const GARDEN: Vault = { id: 'garden', name: 'Garden' }

describe('createRenameFollower', () => {
  it('gives the open vault its new name', () => {
    const open = shallowRef(GARDEN)

    createRenameFollower(open)({ id: 'garden', name: 'Allotment' })

    expect(open.value).toEqual({ id: 'garden', name: 'Allotment' })
  })

  it('leaves the open vault as it is when another one is renamed', () => {
    const open = shallowRef(GARDEN)

    createRenameFollower(open)({ id: 'recipes', name: 'Cooking' })

    expect(open.value).toBe(GARDEN)
  })
})
