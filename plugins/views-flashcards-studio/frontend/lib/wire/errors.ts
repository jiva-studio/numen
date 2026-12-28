/**
 * What a call over the card models, decks and presets failed on, in the words the
 * plugin's windows use. Every code of the API `ErrorCode` is
 * translated here into the plugin's own `ErrorCode`.
 */
import { ErrorCode as ProtoErrorCode } from './notes'
import type { ErrorCode } from '../../types'
import { t } from '../t'

/** The code for each schema code, and null for `CONFLICT`: the window prompts the user about that one. */
const ERROR_CODE: Readonly<Record<ProtoErrorCode, ErrorCode | null>> = {
  [ProtoErrorCode.NOT_FOUND]: 'notFound',
  [ProtoErrorCode.NOT_A_NOTE]: 'notANote',
  [ProtoErrorCode.NOT_TEXT]: 'notText',
  [ProtoErrorCode.TOO_LARGE]: 'tooLarge',
  [ProtoErrorCode.BODY_UNWRITABLE]: 'bodyUnwritable',
  [ProtoErrorCode.UNREADABLE]: 'unreadable',
  [ProtoErrorCode.ALREADY_EXISTS]: 'alreadyExists',
  [ProtoErrorCode.INVALID_NAME]: 'invalidName',
  [ProtoErrorCode.NOT_A_CARD_MODEL]: 'notACardModel',
  [ProtoErrorCode.NOT_A_DECK]: 'notADeck',
  [ProtoErrorCode.DECK_TOO_LARGE]: 'deckTooLarge',
  [ProtoErrorCode.NOT_A_PRESET]: 'notAPreset',
  [ProtoErrorCode.CONFLICT]: null,
}

/** What one answer failed on, and nothing where it succeeded. */
export const findErrorCode = (from: { error?: ProtoErrorCode | undefined }): ErrorCode | null =>
  from.error === undefined ? null : (ERROR_CODE[from.error] ?? null)

/** Whether the file an answer is about had moved past what the caller read. */
export const isStaleAnswer = (from: { error?: ProtoErrorCode | undefined }): boolean =>
  from.error === ProtoErrorCode.CONFLICT

/** The message for one error code. */
export const getErrorWords = (code: ErrorCode): string => t(`error.${code}`)

/** The message for one schema code, and an empty string when there was no error. */
export const formatErrorCodeMessage = (code: ProtoErrorCode | undefined): string => {
  if (code === undefined) return ''
  if (code === ProtoErrorCode.CONFLICT) return t('error.conflict')
  const pluginCode = ERROR_CODE[code]
  return pluginCode ? getErrorWords(pluginCode) : t('error.internal')
}
