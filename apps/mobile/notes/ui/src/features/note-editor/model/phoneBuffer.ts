import { ref, shallowReactive } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { NoteBuffer, VaultChangeEvent } from '@numen/plugin-host'
import { asFailure } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'
import { followRenames } from '@/entities/vault'
import { formatCallClause } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import { createPauseSaver } from './createPauseSaver'

type NoteFiles = Pick<NoteApi, 'readNote' | 'writeNote'>

function createEntry(notes: NoteFiles, path: string, timer: Timer) {
  const target = ref(path)
  const note = createOpenNote(notes, target)
  const error = ref('')
  const ids = new Set<string>()

  async function save(): Promise<void> {
    try {
      const result = await note.keepExisting()
      error.value = result.ok ? '' : result.error
    } catch (failure) {
      error.value = formatCallClause(failure)
    }
  }

  const saver = createPauseSaver(timer, () => runInBackground(save(), reportFailure))
  const read = async () => {
    try {
      const result = await note.read()
      error.value = result.ok ? '' : result.error
    } catch (failure) {
      error.value = formatCallClause(failure)
    }
  }
  runInBackground(read(), reportFailure)

  return {
    ids,
    target,
    note,
    error,
    saver,
    save,
    setBody(body: string) {
      if (note.isReading.value || note.prose.value === body) return
      note.prose.value = body
      saver.schedule()
    },
  }
}

type Entry = ReturnType<typeof createEntry>

/** A mounted note view keeps one open note per path in the current vault. */
export function createPhoneNoteBuffer(notes: NoteFiles, timer: Timer, getVault: () => string) {
  const entries = shallowReactive(new Map<string, Entry>())
  const members = new Map<string, Entry>()

  function open(id: string, path: string): void {
    if (entries.has(id)) return
    const vault = getVault()
    const key = `${vault}/${path}`
    const scoped: NoteFiles = {
      readNote: (name) =>
        vault === getVault()
          ? notes.readNote(name)
          : Promise.resolve(asFailure(t('note.vaultClosed'))),
      writeNote: (name, body, baseline) =>
        vault === getVault()
          ? notes.writeNote(name, body, baseline)
          : Promise.resolve(asFailure(t('note.vaultClosed'))),
    }
    const entry = members.get(key) ?? createEntry(scoped, path, timer)
    members.set(key, entry)
    entries.set(id, entry)
    entry.ids.add(id)
  }

  function discard(id: string): void {
    const entry = entries.get(id)
    if (!entry) return
    entries.delete(id)
    entry.ids.delete(id)
    if (entry.ids.size) return
    entry.saver.stop()
    for (const [key, value] of members) if (value === entry) members.delete(key)
  }

  async function close(id: string): Promise<boolean> {
    const entry = entries.get(id)
    if (!entry) return true
    if (entry.ids.size === 1 && entry.note.hasEdits()) {
      await entry.save()
      if (entry.note.hasEdits()) return false
    }
    discard(id)
    return true
  }

  const buffer: NoteBuffer = {
    open,
    close,
    discard,
    reload: (id, path) => {
      if (entries.get(id)?.note.hasEdits()) return
      discard(id)
      open(id, path)
    },
    setBody: (id, body) => entries.get(id)?.setBody(body),
    save: (id) => runInBackground(entries.get(id)?.save() ?? Promise.resolve(), reportFailure),
    flushPending: (id) => entries.get(id)?.save() ?? Promise.resolve(),
    keep: (id) => runInBackground(entries.get(id)?.save() ?? Promise.resolve(), reportFailure),
    take: (id) => {
      const entry = entries.get(id)
      if (!entry) return
      const path = entry.target.value
      const ids = [...entry.ids]
      for (const member of ids) discard(member)
      for (const member of ids) open(member, path)
    },
    hasUnsavedText: (id) => entries.get(id)?.note.hasEdits() ?? false,
    getOpenNote: (id) => {
      const entry = entries.get(id)
      return {
        path: entry?.target.value ?? '',
        body: entry?.note.prose.value ?? '',
        state: entry?.note.isReading.value ? 'loading' : entry?.error.value ? 'stuck' : 'clean',
        isReadOnly: !entry || Boolean(entry.error.value),
      }
    },
    getErrorMessage: (id) => entries.get(id)?.error.value ?? '',
  }

  function onChange(event: VaultChangeEvent): void {
    const paths = event.paths ?? []
    for (const [key, entry] of [...members]) {
      if (key !== `${getVault()}/${entry.target.value}`) continue
      const previous = entry.target.value
      followRenames({ paths, renamed: event.renamed }, [entry.target])
      if (previous !== entry.target.value) {
        members.delete(key)
        members.set(`${getVault()}/${entry.target.value}`, entry)
      }
      if (
        paths.length === 0 ||
        paths.includes(entry.target.value) ||
        previous !== entry.target.value
      )
        runInBackground(entry.note.refresh(), reportFailure)
    }
  }

  return {
    buffer,
    onChange,
    flush: async () => {
      await Promise.all(
        [...members.values()].filter((entry) => entry.note.hasEdits()).map((entry) => entry.save()),
      )
    },
  }
}
