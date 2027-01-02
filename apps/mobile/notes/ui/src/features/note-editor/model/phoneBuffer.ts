import { shallowReactive } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { getRenamedPath, type NoteBuffer, type VaultChangeEvent } from '@numen/plugin-host'
import { asFailure } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import type { NoteApi } from '@/entities/note'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { createEntry, getEntryState, shouldSaveOnClose, type Entry } from './phoneEntry'

type NoteFiles = Pick<NoteApi, 'readNote' | 'writeNote'>

function refreshEntry(entry: Entry): void {
  if (entry.reader.hasRead.value || entry.note.isReading.value)
    runInBackground(entry.note.refresh(), reportFailure)
  else entry.reader.retryRead()
}

function moveEntry(entry: Entry, members: Map<string, Entry>, key: string, target: string) {
  entry.target.path.value = target
  if (members.get(key) === entry) {
    members.delete(key)
    members.set(`${entry.target.vault}/${target}`, entry)
  }
  refreshEntry(entry)
}

async function checkMissingRename(
  entry: Entry,
  members: Map<string, Entry>,
  key: string,
  target: string,
) {
  if (members.get(key) !== entry || !(await entry.target.isOriginalAt(target))) return
  if (members.get(key) === entry && entry.status.isMissing.value)
    moveEntry(entry, members, key, target)
}

function refreshNotes(
  entries: Map<string, Entry>,
  members: Map<string, Entry>,
  vault: string,
  event: VaultChangeEvent,
): void {
  const paths = event.paths ?? []
  for (const entry of new Set(entries.values())) {
    if (entry.target.vault !== vault) continue
    const path = entry.target.path.value
    const target = getRenamedPath(event.renamed ?? [], path)
    const key = `${vault}/${path}`
    if (entry.status.isMissing.value) {
      if (target) runInBackground(checkMissingRename(entry, members, key, target), reportFailure)
    } else if (target) {
      moveEntry(entry, members, key, target)
    } else if (paths.length === 0 || paths.includes(path)) {
      refreshEntry(entry)
    }
  }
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

function createNoteStore(
  notes: NoteFiles,
  timer: Timer,
  getVault: () => string,
  onFailure: (failure: ActionFailure) => void,
) {
  const report = createFailureReporter(onFailure)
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
    const current = members.get(key)
    const entry =
      current && !current.status.isMissing.value ? current : createEntry(scoped, vault, path, timer)
    entry.reader.retryRead()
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
      entry.saver.clear()
      await entry.save()
      if (shouldSaveOnClose(entry) && !entry.status.isMissing.value) await entry.save()
      if (shouldSaveOnClose(entry)) {
        report(t('note.notSaved'), `${entry.target.path.value} — ${entry.status.error.value}`)
        return false
      }
    }
    discard(id)
    return true
  }

  return {
    entries,
    open,
    close,
    discard,
    openNote: createPageOpener(open, close),
    onChange: (event: VaultChangeEvent) => refreshNotes(entries, members, getVault(), event),
    flush: async () => {
      await Promise.all(
        [...new Set(entries.values())]
          .filter((entry) => entry.note.hasEdits())
          .map((entry) => entry.save()),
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
    keep: (id) => {
      const entry = entries.get(id)
      if (!entry) return
      if (entry.status.isMissing.value) runInBackground(entry.note.keep(), reportFailure)
      else runInBackground(entry.save(), reportFailure)
    },
    take: (id) => {
      const entry = entries.get(id)
      if (!entry) return
      runInBackground(entry.reader.read({ discardEdits: true }), reportFailure)
    },
    hasUnsavedText: (id) => entries.get(id)?.note.hasEdits() ?? false,
    getOpenNote: (id) => {
      const entry = entries.get(id)
      return {
        path: entry?.target.path.value ?? '',
        body: entry?.note.prose.value ?? '',
        state: getEntryState(entry),
        isReadOnly: !entry?.reader.hasRead.value,
      }
    },
    getErrorMessage: (id) => entries.get(id)?.status.error.value ?? '',
  }
}

/** A mounted note view keeps one open note per path in the current vault. */
export function createPhoneNoteBuffer(
  notes: NoteFiles,
  timer: Timer,
  getVault: () => string,
  onFailure: (failure: ActionFailure) => void,
) {
  const store = createNoteStore(notes, timer, getVault, onFailure)
  return {
    buffer: bindNoteBuffer(store),
    openNote: store.openNote,
    onChange: store.onChange,
    flush: store.flush,
  }
}
