/**
 * The state of the dialog that adds or edits a connection: the chosen type, what is typed, and the
 * request that saving sends. A value of a secret stays in this state until it is sent once.
 */
import { computed, reactive } from 'vue'
import { runInBackground } from '@numen/ui'
import { formatError } from '@/shared/api/errors'
import type {
  ConnectionChange,
  ConnectionDraft,
  ConnectionFieldInfo,
  ConnectionInfo,
  ConnectionTypeInfo,
  ConnectionValue,
} from '@/entities/connection'
import type { Result } from '@numen/result'
import {
  createFieldValues,
  createInitialValues,
  getEditableFields,
  getMissingFields,
  getSentFields,
  getSentSecrets,
  getStoredSecretKeys,
  isStoredKeyLost,
} from '@/entities/connection'

/** What the form is made from and where it saves. */
export interface ConnectionFormInput {
  readonly listTypes: () => readonly ConnectionTypeInfo[]
  readonly getConnection: () => ConnectionInfo | undefined
  readonly create: (draft: ConnectionDraft) => Promise<Result<ConnectionInfo, string>>
  readonly update: (change: ConnectionChange) => Promise<Result<ConnectionInfo, string>>
  readonly onSaved: (connection: ConnectionInfo) => void
}

/** What is typed in the form. */
export interface ConnectionFormState {
  typeId: string
  name: string
  values: Record<string, ConnectionValue>
  secrets: Record<string, string>
  hasSubmitted: boolean
  problem: string
  isSaving: boolean
}

/** What the form shows for the chosen type. */
export interface ConnectionFormView {
  readonly type: ConnectionTypeInfo | undefined
  readonly fields: readonly ConnectionFieldInfo[]
  readonly storedKeys: readonly string[]
  readonly missingFields: readonly string[]
  readonly isKeyLost: boolean
}

function createState(input: ConnectionFormInput): ConnectionFormState {
  const stored = input.getConnection()
  return reactive({
    typeId: stored?.typeId ?? input.listTypes().find((one) => one.isAvailable)?.id ?? '',
    name: stored?.name ?? '',
    values: createInitialValues(input.listTypes(), stored),
    secrets: {},
    hasSubmitted: false,
    problem: '',
    isSaving: false,
  })
}

function createView(input: ConnectionFormInput, state: ConnectionFormState) {
  return computed<ConnectionFormView>(() => {
    const type = input.listTypes().find((one) => one.id === state.typeId)
    if (!type) {
      return { type, fields: [], storedKeys: [], missingFields: [], isKeyLost: false }
    }
    const stored = input.getConnection()
    const storedKeys = getStoredSecretKeys(type, stored, state.values)
    return {
      type,
      fields: getEditableFields(type),
      storedKeys,
      missingFields: state.hasSubmitted
        ? getMissingFields(type, state.values, state.secrets, storedKeys)
        : [],
      isKeyLost: isStoredKeyLost(type, stored, state.values),
    }
  })
}

function createActions(
  input: ConnectionFormInput,
  state: ConnectionFormState,
  view: () => ConnectionFormView,
) {
  const chooseType = (id: string): void => {
    state.typeId = id
    const target = input.listTypes().find((one) => one.id === id)
    state.values = target ? createFieldValues(target) : {}
    state.secrets = {}
    state.hasSubmitted = false
    state.problem = ''
  }

  const updateValue = (key: string, value: ConnectionValue): void => {
    state.values = { ...state.values, [key]: value }
  }

  const updateSecret = (key: string, value: ConnectionValue): void => {
    state.secrets = { ...state.secrets, [key]: String(value) }
  }

  const send = (target: ConnectionTypeInfo): Promise<Result<ConnectionInfo, string>> => {
    const stored = input.getConnection()
    const request = {
      name: state.name,
      fields: getSentFields(target, state.values),
      secrets: getSentSecrets(state.secrets),
    }
    if (stored) return input.update({ ...request, id: stored.id, revision: stored.revision })
    return input.create({ ...request, typeId: target.id })
  }

  /** Sends the form. Resolves to the saved connection, or to none; the reason is in `problem`. */
  const save = async (): Promise<ConnectionInfo | null> => {
    if (state.isSaving) return null
    state.problem = ''
    state.hasSubmitted = true
    const { type, missingFields } = view()
    if (!type || missingFields.length > 0) return null
    state.isSaving = true
    const answer = await send(type)
    state.isSaving = false
    if (!answer.ok) state.problem = answer.error
    return answer.ok ? answer.value : null
  }

  /** Sends the form and calls `onSaved` where it was saved. */
  const submit = (): void => {
    runInBackground(
      save().then((saved) => {
        if (saved) input.onSaved(saved)
      }),
      (error) => {
        state.isSaving = false
        state.problem = formatError(error)
      },
    )
  }

  return { chooseType, updateValue, updateSecret, submit }
}

export function useConnectionForm(input: ConnectionFormInput) {
  const state = createState(input)
  const view = createView(input, state)
  return {
    state,
    view,
    availableTypes: computed(() => input.listTypes().filter((one) => one.isAvailable)),
    isEditing: input.getConnection() !== undefined,
    actions: createActions(input, state, () => view.value),
  }
}
