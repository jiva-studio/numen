import { ref } from 'vue'
import { runInBackground } from '@numen/ui'
import { getRowKey, readRows, type StoredRow } from '@/entities/connection'
import type { JsonValue } from '@/shared/api/json'
import type { InstallationConnections } from '../types'

/**
 * The operation of a setting of rows whose change indexes the vault again: its rows hold the model the
 * vectors of the notes are made with.
 */
export const INDEXING_OPERATION = 'llm.embed'

/** What the question about indexing the vault again needs from the page of the rows. */
export interface IndexQuestionSource {
  readonly getConnections: () => InstallationConnections
  readonly getText: (rows: readonly StoredRow[], count: number | undefined) => string
  readonly getOperations: () => readonly string[]
  readonly getDraftCount: () => number
  readonly getValue: () => JsonValue | undefined
  readonly onChange: (rows: readonly StoredRow[]) => void
  readonly onCancel: () => void
}

/**
 * What happens to the complete rows of a setting. A setting that does not index the vault passes them on at
 * once. For one that does, `submit` waits while a row on the page is not complete, passes the rows on when
 * their connections and fields are those in force, and otherwise asks the question with the number of
 * notes once that is counted. `confirm` passes the asked rows on, and `cancel` drops them.
 */
export function useIndexQuestion(source: IndexQuestionSource) {
  const question = ref<{ readonly rows: readonly StoredRow[]; readonly text: string } | undefined>()

  const show = async (rows: readonly StoredRow[]): Promise<void> => {
    const count = await source
      .getConnections()
      .countNotes()
      .catch(() => undefined)
    question.value = { rows, text: source.getText(rows, count) }
  }

  const isIndexChange = (rows: readonly StoredRow[]): boolean => {
    const written = readRows(source.getValue()).map(getRowKey)
    return rows.length > 0 && rows.map(getRowKey).join('\n') !== written.join('\n')
  }

  return {
    question,
    submit: (rows: readonly StoredRow[]): void => {
      if (!source.getOperations().includes(INDEXING_OPERATION)) {
        source.onChange(rows)
        return
      }
      if (source.getDraftCount() !== rows.length) return
      if (isIndexChange(rows)) runInBackground(show(rows), () => undefined)
      else source.onChange(rows)
    },
    confirm: (): void => {
      const rows = question.value?.rows
      question.value = undefined
      if (rows) source.onChange(rows)
    },
    cancel: (): void => {
      question.value = undefined
      source.onCancel()
    },
  }
}
