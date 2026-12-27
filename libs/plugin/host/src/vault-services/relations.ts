/**
 * The calls of the note service that read and write connections between notes.
 */
import { findErrorCode, type createNoteRpc } from '@numen/core-client'
import type { TextLink, VaultRelations } from '@numen/plugin-sdk'
import { asFailure, asValue, type Result } from '@numen/result'
import {
  CONNECTION_ROLES,
  findRelationError,
  mapBacklinks,
  mapConnection,
  mapConnectionToWire,
  roleCodes,
  writeMarker,
} from './relationWords'

/** The calls of NoteService the relationships of a vault are read and written through. */
type RelationCalls = Pick<
  ReturnType<typeof createNoteRpc>,
  | 'getNoteConnection'
  | 'saveNoteConnection'
  | 'deleteNoteConnection'
  | 'createNoteConnectionSide'
  | 'deleteNoteConnectionSide'
  | 'createRelatedNote'
  | 'listBacklinks'
>

const toResult = <E>(error: E | null): Result<void, E> =>
  error === null ? asValue(undefined) : asFailure(error)

/**
 * The relationships a note holds, read and written over `notes`; the links of a text are resolved
 * through `resolveLinks`.
 */
export const createRelations = (
  notes: RelationCalls,
  resolveLinks: (from: string, text: string, vault?: string) => Promise<readonly TextLink[]>,
): VaultRelations => ({
  roles: CONNECTION_ROLES,
  getNoteConnection: async (first, second, type = '') => {
    const answer = await notes.getNoteConnection({ first, second, type })
    const error = findErrorCode(answer)
    if (error !== null) return asFailure(error)
    if (answer.noteConnection === undefined) return asFailure('unreadable')
    return asValue(mapConnection(answer.noteConnection, type))
  },
  saveNoteConnection: async (connection) =>
    toResult(
      findRelationError(
        await notes.saveNoteConnection({ noteConnection: mapConnectionToWire(connection) }),
      ),
    ),
  deleteNoteConnectionSide: async (from, to, type = '') =>
    toResult(findErrorCode(await notes.deleteNoteConnectionSide({ path: from, to, type }))),
  deleteNoteConnection: async (first, second, type = '') =>
    toResult(findErrorCode(await notes.deleteNoteConnection({ first, second, type }))),
  join: async (from, to, side) =>
    toResult(
      findRelationError(
        await notes.createNoteConnectionSide({
          from,
          to,
          side: {
            role: roleCodes[side.role],
            type: side.type ?? '',
            note: side.note ?? '',
            label: side.label ?? '',
            marker: writeMarker(side.marker),
          },
        }),
      ),
    ),
  createRelated: async (request) => {
    const answer = await notes.createRelatedNote({
      from: request.from,
      role: roleCodes[request.role],
      title: request.title ?? '',
      type: request.type ?? '',
      marker: writeMarker(request.marker),
    })
    if (answer.isNameExhausted) return asFailure('nameExhausted')
    const error = findErrorCode(answer)
    return error === null ? asValue(answer.path) : asFailure(error)
  },
  listBacklinks: async (path) => mapBacklinks((await notes.listBacklinks({ path })).backlinks),
  resolveLinks: (text, vault) => resolveLinks('', text, vault),
})
