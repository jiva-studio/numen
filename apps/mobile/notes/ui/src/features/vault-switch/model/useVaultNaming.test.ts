import { describe, expect, it, vi } from 'vitest'
import { shallowRef } from 'vue'
import type { VaultNaming } from '../lib/vaultNaming'
import { useVaultNaming } from './useVaultNaming'

function openNameField(kind: VaultNaming['kind'], name = '') {
  const apply = vi.fn<VaultNaming['apply']>()
  const naming = shallowRef<VaultNaming | null>({ kind, name, apply })
  return { apply, naming, field: useVaultNaming(naming) }
}

describe('the name of a new vault', () => {
  it('has no button until a name is typed', () => {
    const { apply, naming, field } = openNameField('new')
    field.name.value = '  '

    expect(field.button.value).toBeUndefined()
    field.apply()

    expect(apply).not.toHaveBeenCalled()
    expect(naming.value).not.toBeNull()
  })

  it('is given without the spaces around it, and ends the naming', () => {
    const { apply, naming, field } = openNameField('new')
    field.name.value = ' Garden '

    expect(field.button.value).toStrictEqual({ text: 'Create vault “Garden”', canApply: true })
    field.apply()

    expect(apply.mock.calls).toStrictEqual([['Garden']])
    expect(naming.value).toBeNull()
  })
})

describe('the name of a vault that is renamed', () => {
  it.each(['Garden', ' Garden ', ''])('is not given when the field has "%s"', (typed) => {
    const { apply, field } = openNameField('rename', 'Garden')
    expect(field.name.value).toBe('Garden')
    field.name.value = typed

    expect(field.button.value).toStrictEqual({ text: 'Rename', canApply: false })
    field.apply()

    expect(apply).not.toHaveBeenCalled()
  })

  it('is given when it is another one', () => {
    const { apply, field } = openNameField('rename', 'Garden')
    field.name.value = 'Allotment'

    expect(field.button.value).toStrictEqual({ text: 'Rename to “Allotment”', canApply: true })
    field.apply()

    expect(apply.mock.calls).toStrictEqual([['Allotment']])
  })

  it('replaces what was typed for the vault before', () => {
    const { naming, field } = openNameField('new')
    field.name.value = 'Garden'

    naming.value = { kind: 'rename', name: 'Family', apply: () => undefined }

    expect(field.name.value).toBe('Family')
  })
})
