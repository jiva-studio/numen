import { describe, expect, it, vi } from 'vitest'
import { useListEntry } from './useListEntry'

const create = (items: readonly string[] = ['one']) => {
  const onAdd = vi.fn()
  return { onAdd, entry: useListEntry({ getItems: () => items, onAdd }) }
}

describe('useListEntry', () => {
  it('adds the trimmed text and empties the input', () => {
    const { entry, onAdd } = create()
    entry.input('  two ')
    entry.add()
    expect(onAdd).toHaveBeenCalledWith('two')
    expect(entry.text.value).toBe('')
  })

  it('adds nothing for blank text', () => {
    const { entry, onAdd } = create()
    entry.input('   ')
    entry.add()
    expect(onAdd).not.toHaveBeenCalled()
  })

  it('refuses an item already listed and keeps the text', () => {
    const { entry, onAdd } = create()
    entry.input('one')
    entry.add()
    expect(onAdd).not.toHaveBeenCalled()
    expect(entry.listedTwice.value).toBe('one')
    expect(entry.text.value).toBe('one')
  })

  it('forgets the refusal when the text changes or is cleared', () => {
    const { entry } = create()
    entry.input('one')
    entry.add()
    entry.input('on')
    expect(entry.listedTwice.value).toBe('')
    entry.input('one')
    entry.add()
    entry.clear()
    expect(entry.listedTwice.value).toBe('')
    expect(entry.text.value).toBe('')
  })
})
