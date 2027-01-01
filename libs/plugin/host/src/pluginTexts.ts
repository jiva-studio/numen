/**
 * The texts of a plugin's views, read and edited over TextService.
 */
import {
  WIRE_ERROR_CODE,
  type TextClient,
  type TextSegmentMessage,
  type TextVersionMessage,
} from '@numen/core-client'
import type {
  JsonObject,
  JsonValue,
  LiveText,
  Selector,
  TextSegment,
  TextVersion,
  VaultTexts,
} from '@numen/plugin-sdk'
import { asFailure } from '@numen/result'

const readSelector = (raw: string): Selector | undefined => {
  try {
    const parsed: JsonValue = JSON.parse(raw)
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)
      ? (parsed as JsonObject)
      : undefined
  } catch {
    return undefined
  }
}

const readSegment = (one: TextSegmentMessage): TextSegment => {
  const selector = readSelector(one.selector)
  return {
    text: one.text,
    ...(one.heading === '' ? {} : { heading: one.heading }),
    ...(selector === undefined ? {} : { selector }),
    ...(one.lineConfidence === undefined
      ? {}
      : { lineConfidence: { length: one.lineConfidence.length, score: one.lineConfidence.score } }),
  }
}

const readVersion = (one: TextVersionMessage): TextVersion => ({
  id: one.id,
  path: one.path,
  pluginId: one.pluginId,
  key: one.key,
  sourceVersionId: one.sourceVersionId,
  ...(one.sourceProperty === undefined || one.sourceProperty.key === ''
    ? {}
    : { sourceProperty: { key: one.sourceProperty.key, value: one.sourceProperty.value } }),
  kind: one.kind,
  isPartial: one.isPartial,
  createTime: new Date(Number(one.createTimeUnixMs)),
})

const writeSegment = (one: TextSegment) => ({
  text: one.text,
  heading: one.heading ?? '',
  selector: one.selector === undefined ? '' : JSON.stringify(one.selector),
})

/** The texts a plugin's views read and edit. */
export const createPluginTexts = (client: TextClient, pluginId: string): VaultTexts => ({
  readLiveText: async (path): Promise<LiveText | null> => {
    const answer = await client.readLiveText({ path })
    if (answer.version === undefined) return null
    return { version: readVersion(answer.version), segments: answer.segments.map(readSegment) }
  },
  createEdit: async (path, sourceVersionId, segments) => {
    const answer = await client.createTextEdit({
      pluginId,
      path,
      sourceVersionId,
      segments: segments.map(writeSegment),
    })
    if (answer.version !== undefined && answer.error === WIRE_ERROR_CODE.UNSPECIFIED) {
      return { ok: true, value: readVersion(answer.version) }
    }
    return answer.error === WIRE_ERROR_CODE.NOT_FOUND
      ? asFailure({ error: 'notFound', message: `no live version ${sourceVersionId} at ${path}` })
      : asFailure({
          error: 'invalid',
          message: `the segments of the edit of ${path} are not valid`,
        })
  },
})
