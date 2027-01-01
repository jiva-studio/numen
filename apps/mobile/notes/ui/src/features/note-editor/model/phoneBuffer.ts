import { ref, shallowReactive } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import type { NoteBuffer, VaultChangeEvent } from '@numen/plugin-host'
import { asFailure, type Result } from '@numen/result'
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
  const read = async (options?: { discardEdits: true }): Promise<Result<null>> => {
    try {
      const result = await note.read(options)
      error.value = result.ok ? '' : result.error
      return result
    } catch (failure) {
      error.value = formatCallClause(failure)
      return asFailure(error.value)
    }
  }
  const opening = read()

  return {
    ids,
    target,
    note,
    reader: { opening, read },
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

function shouldSaveOnClose(entry: Entry): boolean {
  return entry.ids.size === 1 && entry.note.hasEdits()
}

function createPageOpener(
  open: (id: string, path: string) => Entry,
  close: (id: string) => Promise<boolean>,
) {
  let pageCount = 0
  return (path: string) => {
    const id = `page:${++pageCount}`
    const entry = open(id, path)
    let firstRead = true
    return {
      ...entry.note,
      read: (options?: { discardEdits: true }) => {
        if (!firstRead || options) return entry.reader.read(options)
        firstRead = false
        return entry.reader.opening
      },
      release: () => runInBackground(close(id), reportFailure),
    }
  }
}

function createNoteStore(notes: NoteFiles, timer: Timer, getVault: () => string) {
  const entries = shallowReactive(new Map<string, Entry>())
  const members = new Map<string, Entry>()

  function open(id: string, path: string): Entry {
    const existing = entries.get(id)
    if (existing) return existing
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
    return entry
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
    if (shouldSaveOnClose(entry)) {
      await entry.save()
      if (shouldSaveOnClose(entry)) return false
    }
    discard(id)
    return true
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
    entries,
    open,
    close,
    discard,
    openNote: createPageOpener(open, close),
    onChange,
    flush: async () => {
      await Promise.all(
        [...members.values()].filter((entry) => entry.note.hasEdits()).map((entry) => entry.save()),
      )
    },
  }
}

function bindNoteBuffer(store: ReturnType<typeof createNoteStore>): NoteBuffer {
  const { entries, open, close, discard } = store
  return {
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
      runInBackground(entry.reader.read({ discardEdits: true }), reportFailure)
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
}

/** A mounted note view keeps one open note per path in the current vault. */
export function createPhoneNoteBuffer(notes: NoteFiles, timer: Timer, getVault: () => string) {
  const store = createNoteStore(notes, timer, getVault)
  return {
    buffer: bindNoteBuffer(store),
    openNote: store.openNote,
    onChange: store.onChange,
    flush: store.flush,
  }
}
