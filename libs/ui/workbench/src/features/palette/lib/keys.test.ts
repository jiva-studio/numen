import { describe, expect, it } from 'vitest'
import { MANY } from '../fixtures/actions'
import { createItem } from '../fixtures/items'
import { getActionId, getCommandKeyChord, getShortcuts, isActionsChord } from './keys'

const BOTH = [
  { id: 'travel', text: 'Show in plex' },
  { id: 'open', text: 'Open note' },
]

describe('what a key reaches', () => {
  it('reaches the first action, and the second with Shift', () => {
    const both = createItem('one', { actions: BOTH })
    expect(getActionId(both, false)).toBe('travel')
    expect(getActionId(both, true)).toBe('open')
  })

  it('reaches nothing with Shift when only one action is offered', () => {
    expect(getActionId(createItem('one'), true)).toBe('')
  })

  it('reaches nothing on an item that cannot be chosen', () => {
    expect(getActionId(createItem('one', { isDisabled: true, actions: BOTH }), false)).toBe('')
    expect(getActionId(undefined, false)).toBe('')
  })

  it('passes out a key each, in the order the actions are offered', () => {
    expect(getShortcuts(createItem('one', { actions: BOTH }))).toEqual([
      { action: BOTH[0], key: { icons: ['return'], letter: '' } },
      { action: BOTH[1], key: { icons: ['shift', 'return'], letter: '' } },
    ])
  })

  it('says nothing of the actions past the keys', () => {
    expect(getShortcuts(createItem('one', { actions: MANY })).map((one) => one.action.id)).toEqual([
      'travel',
      'open',
    ])
  })

  it('says nothing at all of an item that cannot be chosen', () => {
    expect(getShortcuts(createItem('one', { isDisabled: true, actions: MANY }))).toEqual([])
    expect(getShortcuts(undefined)).toEqual([])
  })
})

describe('the keystroke that opens the action panel', () => {
  const chord = (
    more: Partial<{ key: string; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean }>,
  ) => ({
    key: 'k',
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    ...more,
  })

  it('is K retained with either of the two keys that hold a chord', () => {
    expect(isActionsChord(chord({ ctrlKey: true }))).toBe(true)
    expect(isActionsChord(chord({ metaKey: true }))).toBe(true)
  })

  it('is the same key in either case', () => {
    expect(isActionsChord(chord({ key: 'K', ctrlKey: true }))).toBe(true)
  })

  it('is not the letter on its own, and not another letter', () => {
    expect(isActionsChord(chord({}))).toBe(false)
    expect(isActionsChord(chord({ key: 'j', ctrlKey: true }))).toBe(false)
  })

  it('is not the same chord with Shift retained, which belongs to whoever takes it', () => {
    expect(isActionsChord(chord({ ctrlKey: true, shiftKey: true }))).toBe(false)
    expect(isActionsChord(chord({ metaKey: true, shiftKey: true }))).toBe(false)
  })

  it('is retained with the key the keyboard in hand puts alongside the space bar', () => {
    expect(getCommandKeyChord('MacIntel')).toEqual({ icons: ['command'], letter: 'K' })
    expect(getCommandKeyChord('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0)')).toEqual({
      icons: ['command'],
      letter: 'K',
    })
    expect(getCommandKeyChord('Linux x86_64')).toEqual({ icons: ['control'], letter: 'K' })
  })
})
