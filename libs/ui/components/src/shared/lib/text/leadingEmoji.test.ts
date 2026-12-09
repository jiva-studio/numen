/**
 * The emoji a name starts with, tested without a screen.
 */
import { describe, expect, it } from 'vitest'
import { splitLeadingEmoji } from './leadingEmoji'

describe('a name that starts with an emoji', () => {
  it('gives the emoji as the icon and the rest as the label', () => {
    expect(splitLeadingEmoji('📦 Hare Krishna 2')).toStrictEqual({
      emoji: '📦',
      label: 'Hare Krishna 2',
    })
  })

  it('takes a sequence joined with zero-width joiners as one emoji', () => {
    expect(splitLeadingEmoji('👨‍👩‍👧 Family')).toStrictEqual({ emoji: '👨‍👩‍👧', label: 'Family' })
  })

  it('takes a skin tone as part of its emoji', () => {
    expect(splitLeadingEmoji('👍🏽 Agreed')).toStrictEqual({ emoji: '👍🏽', label: 'Agreed' })
  })

  it('takes a flag as one emoji', () => {
    expect(splitLeadingEmoji('🇷🇸 Serbian')).toStrictEqual({ emoji: '🇷🇸', label: 'Serbian' })
  })

  it('takes a keycap as one emoji', () => {
    expect(splitLeadingEmoji('1️⃣ First')).toStrictEqual({ emoji: '1️⃣', label: 'First' })
  })

  it('takes a text character that asks for the picture as an emoji', () => {
    expect(splitLeadingEmoji('❤️ Love')).toStrictEqual({ emoji: '❤️', label: 'Love' })
  })

  it('reads a name with no space after the emoji', () => {
    expect(splitLeadingEmoji('📦Boxes')).toStrictEqual({ emoji: '📦', label: 'Boxes' })
  })

  it('keeps the emoji as the label when it is the whole name', () => {
    expect(splitLeadingEmoji('📦')).toStrictEqual({ emoji: '📦', label: '📦' })
    expect(splitLeadingEmoji('📦 ')).toStrictEqual({ emoji: '📦', label: '📦' })
  })
})

describe('a name that does not start with an emoji', () => {
  it('has no icon when the emoji is not at the start', () => {
    expect(splitLeadingEmoji('Hare 📦')).toStrictEqual({ emoji: '', label: 'Hare 📦' })
  })

  it('has no icon when it starts with a digit, a number sign or a copyright sign', () => {
    expect(splitLeadingEmoji('1st shelf')).toStrictEqual({ emoji: '', label: '1st shelf' })
    expect(splitLeadingEmoji('#ideas')).toStrictEqual({ emoji: '', label: '#ideas' })
    expect(splitLeadingEmoji('© notes')).toStrictEqual({ emoji: '', label: '© notes' })
  })

  it('has no icon when it is empty', () => {
    expect(splitLeadingEmoji('')).toStrictEqual({ emoji: '', label: '' })
  })
})
