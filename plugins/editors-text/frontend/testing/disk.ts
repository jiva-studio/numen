/**
 * A vault held in memory: the text files a Text Editor reads and writes, each with the fingerprint
 * its last write left, and the other versions a write kept in conflict copies.
 */
import { vi } from 'vitest'
import { asFailure, asValue, type FileFailure, type FileText } from '@numen/plugin-sdk'

export const createDisk = (files: Record<string, string>) => {
  const held = new Map<string, FileText>()
  const copies: string[] = []
  let writes = 0
  const stamp = () => `at-${++writes}`
  for (const [path, text] of Object.entries(files)) held.set(path, { text, at: stamp() })
  const read = async (path: string) => {
    const one = held.get(path)
    return one ? asValue({ ...one }) : asFailure<FileFailure>('notFound')
  }
  const readText = vi.fn(read)
  const write = async (path: string, text: string, baseline: string | null) => {
    const one = held.get(path)
    if (baseline !== null && !one) return asFailure<FileFailure>('notFound')
    if (one && one.at !== baseline && one.text !== text) copies.push(one.text)
    const at = stamp()
    held.set(path, { text, at })
    return asValue(at)
  }
  const writeText = vi.fn(write)
  return {
    files: { readText, writeText },
    read,
    write,
    copies,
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
  let answer!: () => void
  disk.files.readText.mockImplementationOnce((path) => {
    const held = disk.read(path)
    return new Promise((resolve) => {
      answer = () => resolve(held)
    })
  })
  return () => answer()
}

/** The next write of the disk is made and answered when the returned function is called. */
export const holdNextWrite = (disk: Disk) => {
  let finish!: () => void
  disk.files.writeText.mockImplementationOnce(
    (path, text, baseline) =>
      new Promise((resolve) => {
        finish = () => resolve(disk.write(path, text, baseline))
      }),
  )
  return () => finish()
}
