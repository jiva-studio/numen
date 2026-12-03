/**
 * A vault held in memory: the text files a Text Editor reads and writes, each with the fingerprint
 * its last write left, and a write over an older fingerprint refused as changed.
 */
import { vi } from 'vitest'
import { asFailure, asValue, type FileFailure, type FileText } from '@numen/plugin-sdk'

export const createDisk = (files: Record<string, string>) => {
  const held = new Map<string, FileText>()
  let writes = 0
  const stamp = () => `at-${++writes}`
  for (const [path, text] of Object.entries(files)) held.set(path, { text, at: stamp() })
  const readText = vi.fn(async (path: string) => {
    const one = held.get(path)
    return one ? asValue({ ...one }) : asFailure<FileFailure>('notFound')
  })
  const writeText = vi.fn(async (path: string, text: string, baseline: string | null) => {
    const one = held.get(path)
    if (baseline !== null && one?.at !== baseline) return asFailure<FileFailure>('changed')
    const at = stamp()
    held.set(path, { text, at })
    return asValue(at)
  })
  return {
    files: { readText, writeText },
    getText: (path: string) => held.get(path)?.text,
    getAt: (path: string) => held.get(path)?.at,
    /** Another program writes the file. */
    change: (path: string, text: string) => held.set(path, { text, at: stamp() }),
    /** Another program removes the file. */
    remove: (path: string) => held.delete(path),
  }
}

export type Disk = ReturnType<typeof createDisk>

/** The next read of the disk reads the file now and answers when the returned function is called. */
export const holdNextRead = (disk: Disk) => {
  const read = disk.files.readText.getMockImplementation()!
  let answer!: () => void
  disk.files.readText.mockImplementationOnce((path) => {
    const held = read(path)
    return new Promise((resolve) => {
      answer = () => resolve(held)
    })
  })
  return () => answer()
}
