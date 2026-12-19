/**
 * The backup a plugin asks for through `app:settings.open` on the identity page: the setting `backup.kit` downloads
 * the recovery kit and `backup.words` opens the check of the words, once per request and only while the backup is not
 * made. On a device with no identity the request starts a new one first.
 */
import { watch, type Ref } from 'vue'

const BACKUP_KIT = 'backup.kit'

const BACKUP_WORDS = 'backup.words'

export interface BackupRequest {
  readonly setting: string
}

interface BackupWays {
  readonly create: () => Promise<unknown>
  readonly downloadKit: () => Promise<unknown>
  readonly checkWords: () => Promise<unknown>
  readonly report: (failure: unknown) => void
}

type Identity = { readonly isBackedUp?: boolean } | undefined

export function watchBackupRequest(
  readRequest: () => BackupRequest | null | undefined,
  identity: Readonly<Ref<Identity>>,
  ways: BackupWays,
): void {
  watch(
    () => [readRequest(), identity.value] as const,
    ([request, current], previous) => {
      const isNew = request !== previous?.[0]
      if (request == null || !isBackupRequest(request.setting)) return
      if (current === undefined) {
        if (isNew) ways.create().catch(ways.report)
      } else if (isNew || previous?.[1] === undefined) {
        startBackup(request.setting, current, ways)?.catch(ways.report)
      }
    },
    { immediate: true },
  )
}

const isBackupRequest = (setting: string): boolean =>
  setting === BACKUP_KIT || setting === BACKUP_WORDS

function startBackup(
  setting: string,
  identity: NonNullable<Identity>,
  ways: BackupWays,
): Promise<unknown> | undefined {
  if (identity.isBackedUp !== false) return undefined
  return setting === BACKUP_KIT ? ways.downloadKit() : ways.checkWords()
}
