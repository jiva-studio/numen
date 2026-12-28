import { computed, ref, watch } from 'vue'
import { runInBackground, type SelectChoice } from '@numen/ui'
import {
  CONNECTION_FIELD_TYPE,
  type ConnectionFieldInfo,
  type RowDraft,
  type RowOption,
  type RowOptionList,
} from '@/entities/connection'
import { formatError } from '@/shared/api/errors'
import type { Result } from '@numen/result'
import { t } from '@/shared/lib/t'
import type { ListRowOptions } from './types'

/**
 * What a row reads from the provider of its connection and how it answers. getRowFields returns none while
 * the row names no connection.
 */
export interface RowChoicesSource {
  readonly getRow: () => RowDraft
  readonly getRowFields: () => readonly ConnectionFieldInfo[]
  readonly getOperations: () => readonly string[]
  readonly getListRowOptions: () => ListRowOptions | undefined
}

/**
 * One row field as the row draws it: its choices, why they could not be listed, whether it is open, and
 * whether its choices are being asked from the provider.
 */
export interface RowFieldChoices {
  readonly field: ConnectionFieldInfo
  readonly value: string
  readonly choices: readonly SelectChoice[]
  readonly problem: string
  readonly isDisabled: boolean
  readonly isAsking: boolean
}

interface Listed {
  readonly options: readonly RowOption[]
  readonly problem: string
  readonly isPartial: boolean
  readonly isAsking: boolean
}

async function readAnswer(
  pending: Promise<Result<RowOptionList, string>>,
): Promise<Result<RowOptionList, string>> {
  try {
    return await pending
  } catch (caughtError) {
    return { ok: false, error: formatError(caughtError) }
  }
}

const readChoice = (one: RowOption, isEnum: boolean): SelectChoice => ({
  id: one.value,
  text: one.title || one.value,
  ...(isEnum || one.title === '' || one.title === one.value ? {} : { detail: one.value }),
  ...(one.group === '' ? {} : { group: one.group }),
})

const readChoices = (
  field: ConnectionFieldInfo,
  asked: Listed | undefined,
): readonly SelectChoice[] => {
  const options = field.optionsFrom
    ? (asked?.options ?? [])
    : field.options.map((one) => ({ ...one, group: '' }))
  return [
    ...(field.isRequired ? [] : [{ id: '', text: t('connectionRows.default') }]),
    ...options.map((one) => readChoice(one, field.type === CONNECTION_FIELD_TYPE.enum)),
  ]
}

const readListing = (field: ConnectionFieldInfo, answer: Result<RowOptionList, string>): Listed =>
  answer.ok
    ? { ...answer.value, problem: '', isAsking: false }
    : {
        options: [],
        problem: t('connectionRows.optionsFailed', { title: field.title, detail: answer.error }),
        isPartial: false,
        isAsking: false,
      }

const readValue = (row: RowDraft, field: ConnectionFieldInfo): string =>
  row.options[field.key] ?? ''

const isFieldWaiting = (source: RowChoicesSource, index: number): boolean => {
  const row = source.getRow()
  return (
    row.connection === '' ||
    source
      .getRowFields()
      .slice(0, index)
      .some((one) => one.isRequired && readValue(row, one) === '')
  )
}

const readProblem = (
  source: RowChoicesSource,
  field: ConnectionFieldInfo,
  index: number,
  listing: Listed | undefined,
): string => {
  if (listing && listing.problem !== '') return listing.problem
  if (!field.isRequired || readValue(source.getRow(), field) !== '') return ''
  return isFieldWaiting(source, index)
    ? ''
    : t('connectionRows.chooseValue', { title: field.title.toLowerCase() })
}

const readFieldQueries = (source: RowChoicesSource): string[] => {
  const row = source.getRow()
  const fields = source.getRowFields()
  return fields.map((field, index) =>
    JSON.stringify([
      row.connection,
      field.key,
      ...fields.slice(0, index).map((one) => readValue(row, one)),
    ]),
  )
}

/**
 * The choices of the row fields of the connection a row names. A field that names optionsFrom is asked
 * from the provider whenever the connection or a field before it changes, with the values the row holds
 * so far; a field after an empty required field waits. A field that is not required offers the default
 * of the provider first. No value is chosen for the person: a required field that is open and empty
 * asks for its value. An answer that comes after the row changed again is dropped. A list that missed
 * values the provider could not read then is asked again when the person opens the field.
 */
export function useRowChoices(source: RowChoicesSource) {
  const listed = ref<Readonly<Record<string, Listed>>>({})
  const requests = new Map<string, number>()

  const writeListing = (key: string, listing: Listed | undefined): void => {
    const others = Object.entries(listed.value).filter(([one]) => one !== key)
    listed.value = Object.fromEntries(listing ? [...others, [key, listing]] : others)
  }

  const fields = computed<readonly RowFieldChoices[]>(() =>
    source.getRowFields().map((field, index) => {
      const asked = listed.value[field.key]
      const choices = readChoices(field, asked)
      return {
        field,
        value: readValue(source.getRow(), field),
        choices,
        problem: readProblem(source, field, index, asked),
        isDisabled:
          isFieldWaiting(source, index) ||
          (!field.isRequired && field.type !== CONNECTION_FIELD_TYPE.string && choices.length <= 1),
        isAsking: asked?.isAsking ?? false,
      }
    }),
  )

  const ask = async (field: ConnectionFieldInfo, index: number, isKept = false): Promise<void> => {
    const request = (requests.get(field.key) ?? 0) + 1
    requests.set(field.key, request)
    const list = source.getListRowOptions()
    if (!field.optionsFrom || isFieldWaiting(source, index) || !list) {
      writeListing(field.key, undefined)
      return
    }
    const kept = isKept ? (listed.value[field.key]?.options ?? []) : []
    writeListing(field.key, { options: kept, problem: '', isPartial: false, isAsking: true })
    const row = source.getRow()
    const answer = await readAnswer(
      list(row.connection, field.key, row.options, source.getOperations()),
    )
    if (requests.get(field.key) !== request) return
    writeListing(field.key, readListing(field, answer))
  }

  /**
   * Asks the provider again for the values of a field whose last list missed some, keeping that list on
   * show until the answer comes. A field whose list is whole, or not asked yet, is not asked.
   */
  const askAgainIfPartial = (key: string): void => {
    const index = source.getRowFields().findIndex((one) => one.key === key)
    const field = source.getRowFields()[index]
    if (!field || !listed.value[key]?.isPartial) return
    runInBackground(ask(field, index, true), () => undefined)
  }

  watch(
    () => readFieldQueries(source),
    (next, previous) => {
      source.getRowFields().forEach((field, index) => {
        if (previous?.[index] !== next[index]) runInBackground(ask(field, index), () => undefined)
      })
    },
    { immediate: true },
  )

  return { fields, askAgainIfPartial }
}
