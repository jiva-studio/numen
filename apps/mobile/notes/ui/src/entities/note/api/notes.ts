import type { MobileClients } from '@/shared/api/clients'
import { formatErrorCode } from '@/shared/api/errors'
import { NOTE_ROLE, type NoteRoleCode } from '@numen/core-client'
import type { NoteApi, NoteRole, NoteStamp } from '../lib/note'

const ROLES: Readonly<Record<NoteRole, NoteRoleCode>> = {
  parent: NOTE_ROLE.PARENT,
  child: NOTE_ROLE.CHILD,
  jump: NOTE_ROLE.JUMP,
}

type Stat = { path: string; size: bigint; mtime: bigint }

const mapStamp = (stat: Stat | undefined): NoteStamp | null =>
  stat ? { path: stat.path, size: stat.size, mtime: stat.mtime } : null

/** The calls of the note service over `notes`, in the window's own types. */
export function createNoteApi(notes: MobileClients['notes']): NoteApi {
  return {
    async getOpeningPath() {
      return (await notes.getOpeningNote({})).note?.path ?? null
    },
    async readNote(path) {
      const answer = await notes.readNote({ path })
      if (answer.error) return { ok: false, error: formatErrorCode(answer.error) }
      return { ok: true, value: { prose: answer.body, stamp: mapStamp(answer.fileStat) } }
    },
    async writeNote(path, prose, baseline) {
      const answer = await notes.writeNote({
        path,
        body: prose,
        baseline: baseline ? { prose: baseline.prose, fileStat: baseline.stamp } : undefined,
      })
      if (answer.error) return { ok: false, error: formatErrorCode(answer.error) }
      return { ok: true, value: null }
    },
    async createNote(title) {
      const answer = await notes.createNote({ title, path: '' })
      if (answer.error) return { ok: false, error: formatErrorCode(answer.error) }
      return answer.path
        ? { ok: true, value: answer.path }
        : { ok: false, error: formatErrorCode(answer.error) }
    },
    async createRelatedNote(from, role, title) {
      const answer = await notes.createRelatedNote({ from, role: ROLES[role], title })
      return answer.path
        ? { ok: true, value: answer.path }
        : { ok: false, error: formatErrorCode(answer.error) }
    },
  }
}

/** Reads the note the vault opens with; a vault with none answers the empty path. */
export const createOpeningPathReader = (notes: NoteApi) => async (): Promise<string> =>
  (await notes.getOpeningPath()) ?? ''
