import { asFailure, asValue, type Result, type VaultAttachments } from '@numen/plugin-sdk'
import { getFolder, resolvePath } from '../lib/paths'

async function findNamedImage(
  files: VaultAttachments,
  local: string,
  address: string,
  signal: AbortSignal,
): Promise<Result<string, 'invalid'>> {
  const folders = ['']
  const nearby = await files.list(local)
  const direct = nearby.find((entry) => entry.name === address && !entry.isFolder)
  if (direct) return asValue(direct.path)
  let match: string | undefined
  for (const folder of folders) {
    if (signal.aborted) return asFailure('invalid')
    const entries = folder === local ? nearby : await files.list(folder)
    for (const entry of entries) {
      if (entry.isFolder) {
        folders.push(entry.path)
        continue
      }
      if (entry.name !== address) continue
      if (match) return asFailure('invalid')
      match = entry.path
    }
  }
  return match ? asValue(match) : asFailure('invalid')
}

export async function resolveWikiImage(
  files: VaultAttachments,
  note: string,
  address: string,
  signal: AbortSignal,
): Promise<Result<string, 'invalid'>> {
  const path = resolvePath(note, address)
  if (!path.ok || address.startsWith('.') || address.startsWith('/')) return path
  if (address.includes('/')) return resolvePath('', address)
  return findNamedImage(files, getFolder(note), address, signal)
}
