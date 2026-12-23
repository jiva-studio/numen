/**
 * The notes of a vault in memory behind the real note client, with the rules the core writes a note by: a text ends
 * with a line break, a write against an older text fails, also when the note was removed, a write against no text
 * makes the note, and a write of a text that starts like frontmatter fails. The page receives each change from
 * elsewhere.
 */
import { NOTE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport } from '@numen/core-client/testing'
import type { VaultChangeEvent } from '@numen/plugin-host'
import { createMobileClients } from '@/shared/api/clients'
import { createVaultStream } from './vaultStream'

interface NoteFile {
  readonly body: string
  readonly version: number
}

const FRONTMATTER = '---\n'
const endLine = (body: string): string => (body.endsWith('\n') ? body : `${body}\n`)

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

export function createNoteCore(texts: Readonly<Record<string, string>>) {
  let version = 0
  const createNoteFile = (body: string): NoteFile => ({ body: endLine(body), version: ++version })
  const files = new Map(Object.entries(texts).map(([path, body]) => [path, createNoteFile(body)]))
  const written: string[] = []
  const readGate = createGate()
  const writeGate = createGate()
  const stream = createVaultStream()

  const getStat = (path: string, { body, version: one }: NoteFile) => ({
    path,
    size: BigInt(body.length),
    mtime: BigInt(one),
    hash: `${one}`,
  })

  const tell = (event: VaultChangeEvent): void => {
    if (stream.opened.length > 0) stream.send(event)
  }

  const transport = createCoreTransport({
    notes: {
      getOpeningNote: () => ({}),
      readNote: async ({ path }) => {
        const file = files.get(path)
        await readGate.pass()
        if (!file) return { error: NOTE_ERROR_CODE.NOT_FOUND }
        return { body: file.body, fileStat: getStat(path, file) }
      },
      writeNote: async ({ path, body, baseline }) => {
        await writeGate.pass()
        const file = files.get(path)
        if (body.startsWith(FRONTMATTER)) return { error: NOTE_ERROR_CODE.BODY_UNWRITABLE }
        const isSeen =
          !baseline ||
          (file !== undefined &&
            (baseline.prose === file.body || baseline.fileStat?.hash === `${file.version}`))
        if (!isSeen) return { error: NOTE_ERROR_CODE.CHANGED }
        const next = createNoteFile(body)
        files.set(path, next)
        written.push(path)
        return { fileStat: getStat(path, next) }
      },
    },
  })

  return {
    clients: createMobileClients(transport),
    watch: stream.watch,
    readGate,
    writeGate,
    /** The path of each note written through the client, in order. */
    written,
    getText: (path: string): string | undefined => files.get(path)?.body,
    listPaths: (): readonly string[] => [...files.keys()],
    /** Writes the note as the agent or Numen Sync does; with `isTold` false the page is not told yet. */
    changeNote: (path: string, body: string, isTold = true): void => {
      files.set(path, createNoteFile(body))
      if (isTold) tell({ paths: [path] })
    },
    removeNote: (path: string): void => {
      files.delete(path)
      tell({ paths: [path] })
    },
  }
}
