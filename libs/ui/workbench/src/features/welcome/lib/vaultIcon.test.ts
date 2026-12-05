/**
 * The emoji a vault name starts with, tested without a screen.
 */
import { describe, expect, it } from 'vitest'
import { splitVaultName } from './vaultIcon'

describe('a vault name that starts with an emoji', () => {
  it('gives the emoji as the icon and the rest as the label', () => {
    expect(splitVaultName('📦 Hare Krishna 2')).toStrictEqual({
      emoji: '📦',
      label: 'Hare Krishna 2',
    })
  })

  it('takes a sequence joined with zero-width joiners as one emoji', () => {
    expect(splitVaultName('👨‍👩‍👧 Family')).toStrictEqual({ emoji: '👨‍👩‍👧', label: 'Family' })
  })

  it('takes a skin tone as part of its emoji', () => {
    expect(splitVaultName('👍🏽 Agreed')).toStrictEqual({ emoji: '👍🏽', label: 'Agreed' })
  })

  it('takes a flag as one emoji', () => {
    expect(splitVaultName('🇷🇸 Serbian')).toStrictEqual({ emoji: '🇷🇸', label: 'Serbian' })
  })

  it('takes a keycap as one emoji', () => {
    expect(splitVaultName('1️⃣ First')).toStrictEqual({ emoji: '1️⃣', label: 'First' })
  })

  it('takes a text character that asks for the picture as an emoji', () => {
    expect(splitVaultName('❤️ Love')).toStrictEqual({ emoji: '❤️', label: 'Love' })
  })

  it('reads a name with no space after the emoji', () => {
    expect(splitVaultName('📦Boxes')).toStrictEqual({ emoji: '📦', label: 'Boxes' })
  })

  it('keeps the emoji as the label when it is the whole name', () => {
    expect(splitVaultName('📦')).toStrictEqual({ emoji: '📦', label: '📦' })
    expect(splitVaultName('📦 ')).toStrictEqual({ emoji: '📦', label: '📦' })
  })
})

describe('a vault name that does not start with an emoji', () => {
  it('has no icon when the emoji is not at the start', () => {
    expect(splitVaultName('Hare 📦')).toStrictEqual({ emoji: '', label: 'Hare 📦' })
  })

  it('has no icon when it starts with a digit, a number sign or a copyright sign', () => {
    expect(splitVaultName('1st vault')).toStrictEqual({ emoji: '', label: '1st vault' })
    expect(splitVaultName('#ideas')).toStrictEqual({ emoji: '', label: '#ideas' })
    expect(splitVaultName('© notes')).toStrictEqual({ emoji: '', label: '© notes' })
  })

  it('has no icon when it is empty', () => {
    expect(splitVaultName('')).toStrictEqual({ emoji: '', label: '' })
  })
})
