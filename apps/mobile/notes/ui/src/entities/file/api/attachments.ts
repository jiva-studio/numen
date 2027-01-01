import { createAttachmentClient } from '@numen/core-client'
import type { VaultAttachments } from '@numen/plugin-host'
import type { MobileClients } from '@/shared/api/clients'

/** The files the phone offers a plugin for reading and creating attachments. */
export function createPhoneVaultAttachments(files: MobileClients['files']): VaultAttachments {
  return {
    ...createAttachmentClient(files),
    list: async (folder) =>
      (await files.listFiles({ path: folder })).entries.map((entry) => ({
        path: entry.path,
        name: entry.name,
        isFolder: entry.isFolder,
        isNote: entry.isNote,
        type: entry.type || 'note',
        isAbsent: entry.isAbsent,
        ...(entry.provider && { provider: entry.provider }),
        ...(entry.tabKind && { tabKind: entry.tabKind }),
        ...(entry.modifiedUnixMs && { modifiedAt: Number(entry.modifiedUnixMs) }),
      })),
  }
}
