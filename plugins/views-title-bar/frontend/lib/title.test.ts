import { describe, expect, it } from 'vitest'
import { getTitleParts } from './title'

describe('getTitleParts', () => {
  it('names the application and the vault', () => {
    expect(getTitleParts('numen', 'Orchard notes')).toStrictEqual({
      app: 'numen — ',
      emoji: '',
      vault: 'Orchard notes',
    })
  })

  it('takes the emoji a vault name starts with apart from the rest of the name', () => {
    expect(getTitleParts('numen', '📚 Orchard notes')).toStrictEqual({
      app: 'numen — ',
      emoji: '📚',
      vault: 'Orchard notes',
    })
  })

  it('names only the application when no vault is open', () => {
    expect(getTitleParts('numen', '')).toStrictEqual({ app: 'numen', emoji: '', vault: '' })
  })

  it('treats a vault name of spaces as no vault', () => {
    expect(getTitleParts('numen', '   ')).toStrictEqual({ app: 'numen', emoji: '', vault: '' })
  })
})
