import { createAttachmentClient } from '@numen/core-client'
import type { VaultAttachments } from '@numen/plugin-host'
import type { MobileClients } from '@/shared/api/clients'

type FileEntry = Awaited<ReturnType<MobileClients['files']['listFiles']>>['entries'][number]

function readAttachment(entry: FileEntry) {
  return {
    path: entry.path,
    name: entry.name,
    isFolder: entry.isFolder,
    isNote: entry.isNote,
    type: entry.type || 'note',
    isAbsent: entry.isAbsent,
    ...(entry.provider && { provider: entry.provider }),
    ...(entry.tabKind && { tabKind: entry.tabKind }),
    ...(entry.modifiedUnixMs && { modifiedAt: Number(entry.modifiedUnixMs) }),
  }
}

/** The files the phone offers a plugin for reading and creating attachments. */
export function createPhoneVaultAttachments(files: MobileClients['files']): VaultAttachments {
  const client = createAttachmentClient(files)
  return {
    readBytes: (path) => client.readBytes(path),
    createBytes: (path, content) => client.createBytes(path, content),
    list: async (folder) => (await files.listFiles({ path: folder })).entries.map(readAttachment),
  }
}
