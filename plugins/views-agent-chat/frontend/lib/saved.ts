/**
 * A tab saves a chat identity, the draft and the selected model. The messages are kept by the chat
 * history alone.
 */
import type { JsonValue } from '@numen/plugin-sdk'

/** The connection of the agent and the model a conversation chose. */
export type SavedModel = {
  readonly connectionId: string
  readonly modelId: string
  readonly reasoningId?: string
}

/** What an agent tab saves. `model` is null for a conversation that chose none. */
export type SavedConversation = {
  readonly chatId?: string
  readonly isArchived?: boolean
  readonly question: string
  readonly model: SavedModel | null
}

/** The state an agent tab saves, from its question and the model it chose. */
export const createSavedConversation = (
  question: string,
  model: SavedModel | null = null,
): SavedConversation => ({ question, model })

const isObject = (value: JsonValue | undefined): value is { readonly [key: string]: JsonValue } =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const parseSavedModel = (value: JsonValue | undefined): SavedModel | null => {
  if (!isObject(value)) return null
  const connectionId = value['connectionId']
  const modelId = value['modelId']
  if (typeof connectionId !== 'string' || !connectionId || typeof modelId !== 'string') return null
  const reasoningId = value['reasoningId']
  return typeof reasoningId === 'string'
    ? { connectionId, modelId, reasoningId }
    : { connectionId, modelId }
}

/** The conversation an agent tab saved, and an empty one where the value is not one. */
export const parseSavedConversation = (saved: JsonValue | undefined): SavedConversation => {
  const value = isObject(saved) ? saved : {}
  const question = value['question']
  return {
    ...(typeof value['chatId'] === 'string'
      ? { chatId: value['chatId'], isArchived: value['isArchived'] === true }
      : {}),
    question: typeof question === 'string' ? question : '',
    model: parseSavedModel(value['model']),
  }
}
