/**
 * The note calls of the phone over the answers a test sets: what each note is read as, what a write is answered, and
 * the changes the page is told of. It keeps no text of a write; a test that reads the note again sets what it reads.
 */
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { vi } from 'vitest'
import { createMobileClients } from '@/shared/api/clients'
import { createVaultStream } from './vaultStream'

type NoteAnswers = NonNullable<CoreAnswers['notes']>

/** What a note is read as: its text and the hash of its file, or the error of the read. */
type NoteText = { readonly body: string; readonly hash: string } | { readonly error: number }

/** A write the page sent: the text and the version it is written over, none for a note made again. */
interface SentWrite {
  readonly path: string
  readonly body: string
  readonly over: { readonly prose: string; readonly hash: string } | null
}

/** The hash of the file each note is first read from. */
export const FIRST_HASH = 'first'

/** The hash the write of this number, counted from 1, is answered with. */
export const getWrittenHash = (number: number): string => `written ${number}`

export const REMOVED = { error: NOTE_ERROR_CODE.NOT_FOUND } as const

const createStat = (path: string, hash: string) => ({ path, size: 1n, mtime: 1n, hash })

/** Holds calls back between `close` and `open`. */
function createGate() {
  let waiting: Array<() => void> = []
  let isClosed = false
  return {
    pass: (): Promise<void> =>
      isClosed ? new Promise((resolve) => waiting.push(resolve)) : Promise.resolve(),
    close: (): void => {
      isClosed = true
    },
    open: (): void => {
      isClosed = false
      for (const run of waiting) run()
      waiting = []
    },
    getWaitingCount: (): number => waiting.length,
  }
}

export function createNoteAnswers(texts: Readonly<Record<string, string>>) {
  const reads = new Map<string, NoteText>(
    Object.entries(texts).map(([path, body]) => [path, { body, hash: FIRST_HASH }]),
  )
  const writes: SentWrite[] = []
  const readGate = createGate()
  const writeGate = createGate()
  const stream = createVaultStream()
  const answerWrite = vi.fn<NonNullable<NoteAnswers['writeNote']>>(({ path }) => ({
    fileStat: createStat(path, getWrittenHash(writes.length)),
  }))

  const transport = createCoreTransport({
    notes: {
      getOpeningNote: () => ({}),
      readNote: async ({ path }) => {
        const text = reads.get(path) ?? REMOVED
        await readGate.pass()
        return 'error' in text ? text : { body: text.body, fileStat: createStat(path, text.hash) }
      },
      writeNote: async (request, context) => {
        const { path, body, baseline } = request
        writes.push({
          path,
          body,
          over: baseline ? { prose: baseline.prose, hash: baseline.fileStat?.hash ?? '' } : null,
        })
        await writeGate.pass()
        return answerWrite(request, context)
      },
    },
  })

  const setText = (path: string, text: NoteText): void => {
    reads.set(path, text)
  }

  return {
    clients: createMobileClients(transport),
    watch: stream.watch,
    readGate,
    writeGate,
    /** The writes the page sent, in order. */
    writes,
    /** The answer of a write; the file written unless the test sets another. */
    answerWrite,
    /** Sets what the note is read as from now on. */
    setText,
    /** Tells the page of a change of the vault. */
    tell: (event: VaultChangeEvent): void => stream.send(event),
    /** Sets what the note is read as from now on and tells the page that it changed. */
    changeText: (path: string, text: NoteText): void => {
      setText(path, text)
      stream.send({ paths: [path] })
    },
  }
}
