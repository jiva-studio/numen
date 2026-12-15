import { parseFingerprint } from '@numen/core-client'
import { mapNoteGraph } from '@numen/plugin-loader'
import { formatFingerprint, type VaultNotes } from '@numen/plugin-sdk'
import type { MobileClients } from '@/shared/api/clients'
import { formatErrorCode } from '@/shared/api/errors'
import type { NoteApi } from '../lib/note'

/**
 * The notes of the vault as the phone lends them to a plugin. The phone has no search, so no note is found to link,
 * and it makes no note of its own.
 */
export function createPhoneVaultNotes(notes: MobileClients['notes'], noteApi: NoteApi): VaultNotes {
  return {
    listRelatedNotes: async (paths, depth = 1) =>
      (await notes.listRelatedNotes({ paths: [...paths], depth })).graphs.map(mapNoteGraph),
    getHeadings: () => Promise.resolve(new Map()),
    findNotes: () => Promise.resolve([]),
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
