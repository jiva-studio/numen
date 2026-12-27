/**
 * The notes of a vault in memory behind the real note client, with the rules the core writes a note by: a text ends
 * with a line break, a write that finds another text puts it in a conflict copy when it asks to keep the other version
 * and fails when it does not, a write with a baseline does not make a missing note, and a write of a text that starts
 * like frontmatter fails. The page receives each change of a note, also of its own writes.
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

interface Baseline {
  readonly prose: string
  readonly fileStat?: { readonly hash: string } | undefined
}

const getCopyPath = (path: string, number: number): string =>
  path.replace(/\.md$/, ` (conflict 2026-12-27${number > 1 ? ` ${number}` : ''}).md`)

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

const isSeen = (file: NoteFile | undefined, baseline: Baseline | undefined): boolean =>
  file !== undefined &&
  (baseline?.prose === file.body || baseline?.fileStat?.hash === `${file.version}`)

const findBaselineError = (
  file: NoteFile | undefined,
  baseline: Baseline | undefined,
  isOtherVersionKept: boolean,
) => {
  if (!baseline || isSeen(file, baseline)) return null
  if (!isOtherVersionKept) return NOTE_ERROR_CODE.CONFLICT
  return file ? null : NOTE_ERROR_CODE.NOT_FOUND
}

export function createNoteCore(texts: Readonly<Record<string, string>>) {
  let version = 0
  const createNoteFile = (body: string): NoteFile => ({ body: endLine(body), version: ++version })
  const files = new Map(Object.entries(texts).map(([path, body]) => [path, createNoteFile(body)]))
  const written: string[] = []
  const lostAnswers = { count: 0 }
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

  const keepVersion = (path: string, file: NoteFile): void => {
    let number = 1
    while (files.has(getCopyPath(path, number))) number += 1
    files.set(getCopyPath(path, number), file)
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
      writeNote: async ({ path, body, baseline, isOtherVersionKept }) => {
        await writeGate.pass()
        const file = files.get(path)
        if (body.startsWith(FRONTMATTER)) return { error: NOTE_ERROR_CODE.BODY_UNWRITABLE }
        const error = findBaselineError(file, baseline, isOtherVersionKept)
        if (error !== null) return { error }
        const next = createNoteFile(body)
        if (isOtherVersionKept && file && file.body !== next.body && !isSeen(file, baseline))
          keepVersion(path, file)
        files.set(path, next)
        written.push(path)
        tell({ paths: [path] })
        if (lostAnswers.count > 0) {
          lostAnswers.count -= 1
          throw new Error('the connection was lost')
        }
        return { fileStat: getStat(path, next) }
      },
    },
  })

  return {
    clients: createMobileClients(transport),
    watch: stream.watch,
    readGate,
    writeGate,
    /** Loses the answer to the next write, which reaches the vault. */
    loseNextAnswer: (): void => {
      lostAnswers.count += 1
    },
    /** The path of each note written through the client, in order. */
    written,
    getText: (path: string): string | undefined => files.get(path)?.body,
    /** The texts in the conflict copies of the note, in the order they were made. */
    getCopies: (path: string): readonly string[] => {
      const copies: string[] = []
      for (let number = 1; ; number += 1) {
        const copy = files.get(getCopyPath(path, number))
        if (!copy) return copies
        copies.push(copy.body)
      }
    },
    listPaths: (): readonly string[] => [...files.keys()],
    /** Writes the note as the agent or Numen Sync does; with `isTold` false the page is not told yet. */
    changeNote: (path: string, body: string, isTold = true): void => {
      files.set(path, createNoteFile(body))
      if (isTold) tell({ paths: [path] })
    },
    /** Removes the note elsewhere; with `isTold` false the page is not told. */
    removeNote: (path: string, isTold = true): void => {
      files.delete(path)
      if (isTold) tell({ paths: [path] })
    },
    /** Renames the note elsewhere and returns the function that tells the page. */
    renameNote: (from: string, to: string): (() => void) => {
      const file = files.get(from)
      if (!file) throw new Error(`the vault has no note ${from}`)
      files.delete(from)
      files.set(to, file)
      return () => tell({ paths: [to], renamed: [{ from, to }] })
    },
  }
}
