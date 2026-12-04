import { describe, expect, it } from 'vitest'
import type { ConnectionFieldInfo, RowDraft } from '@/entities/connection'
import { getFieldPatch } from './getFieldPatch'

const createField = (key: string): ConnectionFieldInfo => ({
  key,
  type: 'string',
  title: key,
  description: '',
  isRequired: true,
  isAddress: false,
  options: [],
})

const fields = [createField('provider'), createField('model'), createField('effort')]
const createRow = (options: Record<string, string>): RowDraft => ({
  key: 'row-1',
  connection: 'conn-1',
  options,
})

describe('getFieldPatch', () => {
  it('keeps the fields before the changed one and drops the ones after it', () => {
    const row = createRow({ provider: 'a', model: 'm1', effort: 'high' })
    expect(getFieldPatch(row, fields, 1, 'm2')).toEqual({ options: { provider: 'a', model: 'm2' } })
  })

  it('drops the empty fields before the changed one', () => {
    const row = createRow({ model: 'm1' })
    expect(getFieldPatch(row, fields, 1, 'm2')).toEqual({ options: { model: 'm2' } })
  })

  it('stores no empty value', () => {
    const row = createRow({ provider: 'a', model: 'm1' })
    expect(getFieldPatch(row, fields, 0, '')).toEqual({ options: {} })
  })

  it('changes nothing when the field holds the value', () => {
    const row = createRow({ provider: 'a' })
    expect(getFieldPatch(row, fields, 0, 'a')).toBeUndefined()
  })

  it('treats a missing value as empty', () => {
    expect(getFieldPatch(createRow({}), fields, 0, '')).toBeUndefined()
  })

  it('changes nothing for a field the connection does not have', () => {
    expect(getFieldPatch(createRow({}), fields, 3, 'x')).toBeUndefined()
  })
})
