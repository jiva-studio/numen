import { ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createOpenNote, type NoteApi } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createPauseSaver } from './createPauseSaver'

type NoteFiles = Pick<NoteApi, 'readNote' | 'writeNote'>

export function createEntry(notes: NoteFiles, path: string, timer: Timer) {
  const target = ref(path)
  const note = createOpenNote(notes, target)
  const error = ref('')
  const isMissing = ref(false)
  const hasRead = ref(false)
  const ids = new Set<string>()

  async function run(call: () => Promise<Result<null>>): Promise<Result<null>> {
    try {
      const result = await call()
      isMissing.value = !result.ok && 'isMissing' in result && hasRead.value && note.hasEdits()
      error.value = result.ok ? '' : result.error
      return result
    } catch (failure) {
      error.value = formatCallClause(failure)
      return asFailure(error.value)
    }
  }

  function read(options?: { discardEdits: true }): Promise<Result<null>> {
    return run(async () => {
      const result = await note.read(options)
      if (result.ok) hasRead.value = true
      return result
    })
  }
  let opening = read()

  function retryRead(): void {
    if (!hasRead.value && !note.isReading.value) opening = read()
  }

  async function save(): Promise<void> {
    if (!hasRead.value) {
      retryRead()
      await opening
      return
    }
    await run(note.keepExisting)
  }

  const saver = createPauseSaver(timer, () => runInBackground(save(), reportFailure))

  return {
    ids,
    target,
    note: {
      ...note,
      keep: () => run(note.keep),
      keepExisting: () => run(note.keepExisting),
      keepEdits: () => run(note.keepEdits),
    },
    reader: {
      get opening() {
        return opening
      },
      read,
      retryRead,
      hasRead,
    },
    status: { error, isMissing },
    saver,
    save,
    setBody(body: string) {
      if (!hasRead.value || note.isReading.value || note.prose.value === body) return
      note.prose.value = body
      saver.schedule()
    },
  }
}

export type Entry = ReturnType<typeof createEntry>

export function shouldSaveOnClose(entry: Entry): boolean {
  return entry.ids.size === 1 && entry.note.hasEdits()
}

export function getEntryState(entry: Entry | undefined): string {
  if (entry?.note.isReading.value) return 'loading'
  if (entry?.status.isMissing.value) return 'gone'
  return entry?.status.error.value ? 'stuck' : 'clean'
}
