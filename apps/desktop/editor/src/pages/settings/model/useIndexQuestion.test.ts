import { describe, expect, it, vi } from 'vitest'
import { writeRows, type StoredRow } from '@/entities/connection'
import type { JsonValue } from '@/shared/api/json'
import type { InstallationConnections } from '../types'
import { INDEXING_OPERATION, useIndexQuestion } from './useIndexQuestion'

const rowOf = (connection: string, model: string): StoredRow => ({
  connection,
  options: { model },
})

const flush = () => new Promise((done) => setTimeout(done, 0))

const create = (
  options: {
    operations?: readonly string[]
    drafts?: number
    value?: JsonValue | undefined
  } = {},
) => {
  const onChange = vi.fn()
  const onCancel = vi.fn()
  const question = useIndexQuestion({
    getConnections: () =>
      ({ countNotes: () => Promise.resolve(3) }) as unknown as InstallationConnections,
    getText: (_rows, count) => `${count} notes`,
    getOperations: () => options.operations ?? [INDEXING_OPERATION],
    getDraftCount: () => options.drafts ?? 1,
    getValue: () => options.value,
    onChange,
    onCancel,
  })
  return { ...question, onChange, onCancel }
}

describe('useIndexQuestion', () => {
  it('passes the rows on at once when the setting does not index the vault', () => {
    const { submit, onChange, question } = create({ operations: ['llm.chat'] })
    const rows = [rowOf('a', 'm')]
    submit(rows)
    expect(onChange).toHaveBeenCalledWith(rows)
    expect(question.value).toBeUndefined()
  })

  it('does nothing while a row on the page is not complete', async () => {
    const { submit, onChange, question } = create({ drafts: 2 })
    submit([rowOf('a', 'm')])
    await flush()
    expect(onChange).not.toHaveBeenCalled()
    expect(question.value).toBeUndefined()
  })

  it('passes the rows on when they are the ones in force', async () => {
    const value: JsonValue = writeRows([rowOf('a', 'm')])
    const { submit, onChange, question } = create({ value })
    submit([rowOf('a', 'm')])
    await flush()
    expect(onChange).toHaveBeenCalledOnce()
    expect(question.value).toBeUndefined()
  })

  it('asks before the rows that differ are passed on', async () => {
    const { submit, confirm, onChange, question } = create()
    const rows = [rowOf('a', 'm')]
    submit(rows)
    await flush()
    expect(onChange).not.toHaveBeenCalled()
    expect(question.value).toEqual({ rows, text: '3 notes' })
    confirm()
    expect(onChange).toHaveBeenCalledWith(rows)
    expect(question.value).toBeUndefined()
  })

  it('drops the rows when the question is cancelled', async () => {
    const { submit, cancel, onChange, onCancel, question } = create()
    submit([rowOf('a', 'm')])
    await flush()
    cancel()
    expect(onChange).not.toHaveBeenCalled()
    expect(onCancel).toHaveBeenCalledOnce()
    expect(question.value).toBeUndefined()
  })

  it('asks nothing for no rows', async () => {
    const { submit, onChange, question } = create({ value: [], drafts: 0 })
    submit([])
    await flush()
    expect(onChange).toHaveBeenCalledWith([])
    expect(question.value).toBeUndefined()
  })
})
