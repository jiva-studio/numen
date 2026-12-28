/** The card models and the presets the deck tabs offer, as the vault lists them. */
import { describe, expect, it, vi } from 'vitest'
import type { PresetChoice } from '../../../lib/presets'
import type { CardModelSummary } from '../../../types'
import { t } from '../../../lib/t'
import { useDeckLists } from './useDeckLists'

const ANIMAL: CardModelSummary = { path: 'Animal.md', title: 'Animal', fields: ['Name'] }

const open = () => {
  const state = {
    isDown: false,
    cardModels: [ANIMAL] as readonly CardModelSummary[],
    presets: [{ path: 'Slow.md', title: 'Slow' }] as readonly PresetChoice[],
  }
  const cardModels = vi.fn(async () => {
    if (state.isDown) throw new Error('down')
    return { cardModels: state.cardModels, total: state.cardModels.length }
  })
  const list = vi.fn(async () => {
    if (state.isDown) throw new Error('down')
    return state.presets
  })
  return { state, cardModels, list, lists: useDeckLists({ cardModels }, { list }) }
}

describe('the card models a card may be cut by', () => {
  it('are none before a listing answers', () => {
    const { lists } = open()

    expect(lists.summaries.value).toStrictEqual([])
    expect(lists.cardModels.value).toStrictEqual([])
  })

  it('are what the last listing answered', async () => {
    const { lists } = open()

    await lists.list()

    expect(lists.cardModels.value).toStrictEqual([{ name: 'Animal', fields: ['Name'] }])
  })

  it('stand as they are where another listing answers the same', async () => {
    const { lists, state } = open()
    await lists.list()
    const was = lists.cardModels.value
    state.cardModels = [{ ...ANIMAL }]

    await lists.list()

    expect(lists.cardModels.value).toBe(was)
  })
})

describe('the presets a deck may be put on', () => {
  it('are the defaults, then each preset the vault lists', async () => {
    const { lists, state } = open()
    state.presets = [
      { path: 'Slow.md', title: 'Slow' },
      { path: 'presets/Fast.md', title: '' },
    ]

    await lists.list()

    expect(lists.choices.value).toStrictEqual([
      { path: '', name: t('preset.defaults') },
      { path: 'Slow.md', name: 'Slow' },
      { path: 'presets/Fast.md', name: 'Fast.md' },
    ])
  })
})

describe('the lists requested again', () => {
  it('are not listed before a listing failed', async () => {
    const { lists, cardModels, list } = open()

    await lists.listAgain()

    expect(cardModels).not.toHaveBeenCalled()
    expect(list).not.toHaveBeenCalled()
  })

  it('are listed once a listing failed, and keep what they had until then', async () => {
    const { lists, state, cardModels, list } = open()
    await lists.list()
    state.isDown = true
    await lists.list()
    expect(lists.cardModels.value).toHaveLength(1)
    expect(lists.choices.value).toHaveLength(2)

    await lists.listAgain()

    expect(cardModels).toHaveBeenCalledTimes(3)
    expect(list).toHaveBeenCalledTimes(3)
  })

  it('are not listed once a listing answered after the failure', async () => {
    const { lists, state, cardModels, list } = open()
    state.isDown = true
    await lists.list()
    state.isDown = false
    await lists.list()

    await lists.listAgain()

    expect(cardModels).toHaveBeenCalledTimes(2)
    expect(list).toHaveBeenCalledTimes(2)
  })
})
