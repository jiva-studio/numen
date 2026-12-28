/**
 * A vault held in memory: the text files a Text Editor reads and writes, each with the fingerprint
 * its last write left.
 */
import { vi } from 'vitest'
import { asFailure, asValue, type FileFailure, type FileText } from '@numen/plugin-sdk'

export const createDisk = (files: Record<string, string>) => {
  const held = new Map<string, FileText>()
  let writes = 0
  const change = (path: string, text: string): string => {
    const at = `at-${++writes}`
    held.set(path, { text, at })
    return at
  }
  for (const [path, text] of Object.entries(files)) change(path, text)

  const readText = vi.fn(async (path: string) => {
    const one = held.get(path)
    return one ? asValue({ ...one }) : asFailure<FileFailure>('notFound')
  })
  const writeText = vi.fn(async (path: string, text: string, baseline: string | null) =>
    baseline !== null && !held.has(path)
      ? asFailure<FileFailure>('notFound')
      : asValue(change(path, text)),
  )
  return {
    files: { readText, writeText },
    getText: (path: string) => held.get(path)?.text,
    /** Another program writes the file. */
    change,
    /** Another program removes the file. */
    remove: (path: string) => held.delete(path),
  }
}

export type Disk = ReturnType<typeof createDisk>
