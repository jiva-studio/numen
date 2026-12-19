import { ref } from 'vue'
import { getNow } from '@numen/ui'
import type { IdentityApi } from '@/entities/identity'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { isReminderDue, readReminderClosing, writeReminderClosing } from '../lib/reminderSchedule'

const CLOSING_KEY = 'numen.backup-reminder'

/**
 * The reminder to back up the identity of the phone: shown while the core keeps the recovery words of the identity and
 * the schedule of its closes says so. `load` reads both again; `close` puts it away and keeps the close in `storage`.
 */
export function useBackupReminder(
  identity: Pick<IdentityApi, 'getIdentity'>,
  storage: DevicePreferences,
  now: () => number = getNow,
) {
  const isShown = ref(false)

  async function load(): Promise<void> {
    const found = await identity.getIdentity()
    if (!found.ok || found.value === undefined || found.value.isBackedUp) {
      isShown.value = false
      return
    }
    isShown.value = isReminderDue(readReminderClosing(await storage.getItem(CLOSING_KEY)), now())
  }

  async function close(): Promise<void> {
    isShown.value = false
    const closing = readReminderClosing(await storage.getItem(CLOSING_KEY))
    await storage.setItem(CLOSING_KEY, writeReminderClosing({ count: (closing?.count ?? 0) + 1, closedAt: now() }))
  }

  return { isShown, load, close }
}
