import { computed, ref } from 'vue'
import type { Timer } from '@numen/mobile-ui'
import { asFailure, type Result } from '@numen/result'
import { reportFailure, runInBackground } from '@numen/ui'
import { createEditedText, createOpenNote, type NoteApi } from '@/entities/note'
import { formatCallClause } from '@/shared/api/errors'
import { createPauseSaver } from './createPauseSaver'

type NoteFiles = Pick<NoteApi, 'readNote' | 'writeNote'>

/** A failed save can precede the rename notification. Check the last known version at its new path. */
async function isOriginalAt(
  notes: NoteFiles,
  text: ReturnType<typeof createEditedText>,
  path: string,
): Promise<boolean> {
  const hash = text.getBaseline().stamp?.hash
  if (!hash) return false
  const answer = await notes.readNote(path)
  return answer.ok && answer.value.stamp?.hash === hash && !text.isChanged(answer.value)
}

export function createEntry(notes: NoteFiles, vault: string, path: string, timer: Timer) {
  const target = ref(path)
  const missingError = ref('')
  const text = createEditedText()
  const note = createOpenNote(notes, target, missingError, text)
  const error = ref('')
  const isMissing = computed(() => Boolean(missingError.value))
  const hasRead = ref(false)
  const ids = new Set<string>()

  async function run(call: () => Promise<Result<null>>): Promise<Result<null>> {
    try {
      const result = await call()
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
    target: { vault, path: target, isOriginalAt: (path: string) => isOriginalAt(notes, text, path) },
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
    status: { error: computed(() => error.value || missingError.value), isMissing },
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
