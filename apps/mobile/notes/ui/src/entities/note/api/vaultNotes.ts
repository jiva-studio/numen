import { parseFingerprint } from '@numen/core-client'
import {
  formatFingerprint,
  mapNoteGraph,
  removeDuplicateNotes,
  type VaultNotes,
} from '@numen/plugin-host'
import type { MobileClients } from '@/shared/api/clients'
import { formatErrorCode } from '@/shared/api/errors'
import type { NoteApi } from '../lib/note'

/** How many notes a search for a note to link to answers with, where the plugin names no number. */
const FOUND_LIMIT = 20

/** The notes of the vault as the phone lends them to a plugin. The phone makes no note of its own. */
export function createPhoneVaultNotes(
  notes: MobileClients['notes'],
  noteApi: NoteApi,
  search: MobileClients['search'],
): VaultNotes {
  return {
    listRelatedNotes: async (paths, depth = 1) =>
      (await notes.listRelatedNotes({ paths: [...paths], depth })).graphs.map(mapNoteGraph),
    getHeadings: () => Promise.resolve(new Map()),
    findNotes: async (query, limit = FOUND_LIMIT) =>
      removeDuplicateNotes(
        (await search.searchNames({ query, limit })).matches.flatMap(({ note }) =>
          note ? [{ path: note.path, title: note.title }] : [],
        ),
      ),
    createUntitledNote: () => Promise.resolve(''),
    read: async (path) => {
      const answer = await noteApi.readNote(path)
      if (!answer.ok) return { body: '', error: answer.error }
      const at = formatFingerprint(answer.value.stamp ?? undefined)
      return { body: answer.value.prose, ...(at === undefined ? {} : { at }) }
    },
    writeBody: async (path, body, observed) => {
      const answer = await notes.writeNote({
        path,
        body,
        baseline: { prose: observed.body, fileStat: parseFingerprint(observed.at) },
      })
      if (answer.error) throw new Error(formatErrorCode(answer.error))
      return formatFingerprint(answer.fileStat) ?? ''
    },
    readProperties: () => Promise.resolve({}),
  }
}
