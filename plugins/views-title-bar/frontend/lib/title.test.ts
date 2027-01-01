import { describe, expect, it } from 'vitest'
import { getTitleParts, readVaultPositionSetting } from './title'

describe('readVaultPositionSetting', () => {
  it('places the vault at the left only when the setting says left', () => {
    expect(readVaultPositionSetting('left')).toBe('left')
    for (const value of ['center', undefined, 'right', 1]) {
      expect(readVaultPositionSetting(value)).toBe('center')
    }
  })
})

describe('getTitleParts', () => {
  it('names the application and the vault', () => {
    expect(getTitleParts('numen', 'Orchard notes', 'center')).toStrictEqual({
      app: 'numen — ',
      emoji: '',
      vault: 'Orchard notes',
    })
  })

  it('takes the emoji a vault name starts with apart from the rest of the name', () => {
    expect(getTitleParts('numen', '📚 Orchard notes', 'center')).toStrictEqual({
      app: 'numen — ',
      emoji: '📚',
      vault: 'Orchard notes',
    })
  })

  it('names only the application when no vault is open', () => {
    expect(getTitleParts('numen', '', 'center')).toStrictEqual({
      app: 'numen',
      emoji: '',
      vault: '',
    })
  })

  it('treats a vault name of spaces as no vault', () => {
    expect(getTitleParts('numen', '   ', 'center')).toStrictEqual({
      app: 'numen',
      emoji: '',
      vault: '',
    })
  })

  it('shows only the vault at the left and keeps its emoji', () => {
    expect(getTitleParts('numen', 'Orchard notes', 'left')).toStrictEqual({
      app: '',
      emoji: '',
      vault: 'Orchard notes',
    })
    expect(getTitleParts('numen', '📚 Orchard notes', 'left')).toStrictEqual({
      app: '',
      emoji: '📚',
      vault: 'Orchard notes',
    })
  })

  it('leaves the left title empty when no vault is open', () => {
    expect(getTitleParts('numen', '', 'left')).toStrictEqual({ app: '', emoji: '', vault: '' })
  })
})
