import { describe, expect, it, vi } from 'vitest'
import { useListEntry } from './useListEntry'

const create = (items: readonly string[] = ['one']) => {
  const onAdd = vi.fn()
  return { onAdd, entry: useListEntry({ getItems: () => items, onAdd }) }
}

describe('useListEntry', () => {
  it('is closed until a person starts it', () => {
    const { entry } = create()
    expect(entry.isAdding.value).toBe(false)
    entry.start()
    expect(entry.isAdding.value).toBe(true)
  })

  it('adds the trimmed text and closes with an empty text', () => {
    const { entry, onAdd } = create()
    entry.start()
    entry.input('  two ')
    entry.commit()
    expect(onAdd).toHaveBeenCalledWith('two')
    expect(entry.isAdding.value).toBe(false)
    expect(entry.text.value).toBe('')
  })

  it('adds nothing for blank text and closes', () => {
    const { entry, onAdd } = create()
    entry.start()
    entry.input('   ')
    entry.commit()
    expect(onAdd).not.toHaveBeenCalled()
    expect(entry.isAdding.value).toBe(false)
  })

  it('adds nothing for an item already listed and closes', () => {
    const { entry, onAdd } = create()
    entry.start()
    entry.input(' one ')
    entry.commit()
    expect(onAdd).not.toHaveBeenCalled()
    expect(entry.isAdding.value).toBe(false)
    expect(entry.text.value).toBe('')
  })

  it('adds nothing for a second commit of the same row', () => {
    const { entry, onAdd } = create()
    entry.start()
    entry.input('two')
    entry.commit()
    entry.commit()
    expect(onAdd).toHaveBeenCalledTimes(1)
  })

  it('discards the text without adding it', () => {
    const { entry, onAdd } = create()
    entry.start()
    entry.input('two')
    entry.discard()
    expect(onAdd).not.toHaveBeenCalled()
    expect(entry.isAdding.value).toBe(false)
    expect(entry.text.value).toBe('')
  })
})
