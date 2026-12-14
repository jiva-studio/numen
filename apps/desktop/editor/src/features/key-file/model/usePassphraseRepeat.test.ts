import { describe, expect, it } from 'vitest'
import { usePassphraseRepeat } from './usePassphraseRepeat'

describe('usePassphraseRepeat', () => {
  it('waits for the passphrase', () => {
    expect(usePassphraseRepeat().isComplete.value).toBe(false)
  })

  it('is complete when the passphrase is repeated', () => {
    const entry = usePassphraseRepeat()
    entry.passphrase.value = 'moon river'
    entry.confirmation.value = 'moon river'

    expect(entry.isComplete.value).toBe(true)
    expect(entry.isMismatch.value).toBe(false)
  })

  it('names a repeat that differs', () => {
    const entry = usePassphraseRepeat()
    entry.passphrase.value = 'moon river'
    entry.confirmation.value = 'moon'

    expect(entry.isMismatch.value).toBe(true)
    expect(entry.isComplete.value).toBe(false)
  })
})
