import { browserTimer } from '@numen/mobile-ui'
import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { createPhoneNoteBuffer } from './phoneBuffer'

function createViews() {
  let vault = 'lake'
  const readNote = vi.fn().mockResolvedValue({ ok: true, value: { prose: 'First', stamp: null } })
  const writeNote = vi.fn().mockResolvedValue({ ok: true, value: null })
  const views = createPhoneNoteBuffer({ readNote, writeNote }, browserTimer, () => vault)
  return {
    ...views,
    readNote,
    writeNote,
    switchVault: () => {
      vault = 'river'
    },
  }
}

describe('mounted note views on the phone', () => {
  it('shares pending text and saves once when the last view closes', async () => {
    const { buffer, readNote, writeNote } = createViews()
    buffer.open('one', 'Water.md')
    buffer.open('two', 'Water.md')
    await flushPromises()
    expect(readNote).toHaveBeenCalledTimes(1)
    buffer.setBody('one', 'New text')
    expect(buffer.getOpenNote('two').body).toBe('New text')
    await buffer.close('one')
    await buffer.close('two')
    expect(writeNote).toHaveBeenCalledTimes(1)
    expect(writeNote).toHaveBeenCalledWith('Water.md', 'New text', { prose: 'First', stamp: null })
  })

  it('keeps pending text out of a different vault', async () => {
    const { buffer, switchVault, writeNote } = createViews()
    buffer.open('one', 'Water.md')
    await flushPromises()
    buffer.setBody('one', 'New text')
    switchVault()
    expect(await buffer.close('one')).toBe(false)
    expect(writeNote).not.toHaveBeenCalled()
    expect(buffer.getOpenNote('one').body).toBe('New text')
    buffer.discard('one')
  })
})
