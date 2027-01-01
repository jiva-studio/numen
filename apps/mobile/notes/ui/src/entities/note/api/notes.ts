import type { Ref } from 'vue'
import type { MobileClients } from '@/shared/api/clients'
import { formatCodeClause } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import { NOTE_ERROR_CODE, NOTE_ROLE, resolveTextLinks, type NoteRoleCode } from '@numen/core-client'
import { asFailure, asValue, type Result } from '@numen/result'
import type { NoteApi, NoteRole, NoteStamp } from '../lib/note'

const ROLES: Readonly<Record<NoteRole, NoteRoleCode>> = {
  parent: NOTE_ROLE.PARENT,
  child: NOTE_ROLE.CHILD,
  jump: NOTE_ROLE.JUMP,
}

type Stat = { path: string; size: bigint; mtime: bigint; hash: string }

/** What the core answers to a note it was asked to make. */
type MadeAnswer = { path: string; error: number; isNameExhausted: boolean }

const readMadePath = (answer: MadeAnswer): Result<string> => {
  if (answer.error) return asFailure(formatCodeClause(answer.error))
  if (answer.isNameExhausted) return asFailure(t('note.untitledNamesTaken'))
  return answer.path ? asValue(answer.path) : asFailure(t('note.nothingCreated'))
}

const mapNoteError = (error: number) =>
  error === NOTE_ERROR_CODE.NOT_FOUND
    ? ({ ok: false, error: formatCodeClause(error), isMissing: true } as const)
    : ({ ok: false, error: formatCodeClause(error) } as const)

const mapStamp = (stat: Stat | undefined): NoteStamp | null =>
  stat ? { path: stat.path, size: stat.size, mtime: stat.mtime, hash: stat.hash } : null

/** The calls of the note service over `notes`, in the window's own types. */
export function createNoteApi(notes: MobileClients['notes']): NoteApi {
  return {
    async getOpeningPath() {
      return (await notes.getOpeningNote({})).note?.path ?? null
    },
    async readNote(path) {
      const answer = await notes.readNote({ path })
      if (answer.error) return mapNoteError(answer.error)
      return { ok: true, value: { prose: answer.body, stamp: mapStamp(answer.fileStat) } }
    },
    async writeNote(path, prose, baseline) {
      const answer = await notes.writeNote({
        path,
        body: prose,
        baseline: baseline
          ? { prose: baseline.prose, fileStat: baseline.stamp ?? undefined }
          : undefined,
        isOtherVersionKept: true,
      })
      if (answer.error) return mapNoteError(answer.error)
      return { ok: true, value: mapStamp(answer.fileStat) }
    },
    async findNotePaths(addresses, from) {
      const text = addresses.map((address) => `[[${address}]]`).join('\n')
      const links = await resolveTextLinks(notes, { text, from })
      return new Map(
        links.filter(({ path }) => path !== '').map(({ raw, path }) => [raw.slice(2, -2), path]),
      )
    },
    async createNote(title) {
      return readMadePath(await notes.createNote({ title, path: '' }))
    },
    async createRelatedNote(from, role, title) {
      return readMadePath(await notes.createRelatedNote({ from, role: ROLES[role], title }))
    },
  }
}

/**
 * Reads the note the vault opens with; a vault with none answers the empty path. With a `focus` that names no note,
 * the note read becomes the focus: the first note of a vault that had none.
 */
export const createOpeningPathReader =
  (notes: NoteApi, focus?: Ref<string | null>) => async (): Promise<string> => {
    const path = (await notes.getOpeningPath()) ?? ''
    if (focus && path && !focus.value) focus.value = path
    return path
  }

export const createNoteResolver =
  (notes: Pick<NoteApi, 'findNotePaths'>) => async (from: string, name: string) =>
    (await notes.findNotePaths([name], from)).get(name) ?? ''
