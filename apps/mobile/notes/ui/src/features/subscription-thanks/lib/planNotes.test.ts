import { describe, expect, it } from 'vitest'
import { getPlanNotes } from './planNotes'

const listTexts = (usageMultiple: number): string[] =>
  getPlanNotes({ name: 'Plus', quotaBytes: 20 * 2 ** 30, usageMultiple }).map((note) => note.text)

describe('getPlanNotes', () => {
  it('lists what the plan gives with its storage and its usage', () => {
    expect(listTexts(5)).toStrictEqual(['All your devices', 'Numen agent', 'Dictation', '20 GB', '5× usage'])
  })

  it('leaves out a usage the server does not send', () => {
    expect(listTexts(0)).toStrictEqual(['All your devices', 'Numen agent', 'Dictation', '20 GB'])
  })
})
