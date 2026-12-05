/**
 * The calls that ask the file service about downloads: how far one has come, and whether a file waits for its
 * bytes.
 */
import { createDownloadClient, getUnmetRequirement } from '@numen/core-client'
import { ReportedError } from '@numen/result'
import type { WindowClients } from '@/shared/api/clients'
import { WORDS } from '../words'

/** The condition the core names when the sync plugin does not start because the device has no identity. */
const IDENTITY_REQUIREMENT = 'identity'

export const createDownloadApi = (files: WindowClients['files']) => ({
  /** Brings the bytes of an absent file onto this device; a failure is the call's own, to be shown with `formatError`. */
  fetchFile: async (path: string): Promise<void> => {
    try {
      await files.fetchFile({ path })
    } catch (failure) {
      if (getUnmetRequirement(failure) === IDENTITY_REQUIREMENT) {
        throw new ReportedError(WORDS.downloadNeedsIdentity)
      }
      throw failure
    }
  },

  getDownloadProgress: (path: string) => createDownloadClient(files).getDownloadProgress(path),

  isFileAbsent: async (path: string): Promise<boolean> => {
    const slash = path.lastIndexOf('/')
    const listed = await files.listFiles({ path: path.slice(0, Math.max(slash, 0)) })
    return listed.entries.some((one) => one.path === path && one.isAbsent)
  },
})
