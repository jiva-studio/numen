import type { ConnectionFieldInfo, RowDraft, StoredRow } from '@/entities/connection'

/**
 * The change of a row when the row field at `index` takes `value`: the fields before it are kept, the ones
 * after it, whose values depend on it, are dropped, and an empty value is not stored. Undefined when the
 * field is unknown or already holds the value.
 */
export function getFieldPatch(
  row: RowDraft,
  rowFields: readonly ConnectionFieldInfo[],
  index: number,
  value: string,
): Partial<StoredRow> | undefined {
  const field = rowFields[index]
  if (!field || value === (row.options[field.key] ?? '')) return undefined
  const kept = rowFields.slice(0, index).map((one) => [one.key, row.options[one.key] ?? ''])
  return {
    options: Object.fromEntries([...kept, [field.key, value]].filter(([, one]) => one !== '')),
  }
}
