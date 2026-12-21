/**
 * The device list kept fresh while it is on the screen, the question before a revoke, and the notes of the devices linked
 * since the list was last on the screen, which leaving it records in the storage of this window.
 */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { getNow, runInBackground } from '@numen/ui'
import type { DeviceInfo } from '@/entities/identity'
import { formatLongDate } from '@/shared/lib/dates'
import { getLatestLink, listJoinedDevices } from '../lib/joined'
import { WORDS } from '../words'
import type { DeviceCalls } from './types'

const REFRESH_MS = 2000
const SEEN_KEY = 'numen.devices.seenAt'

export function useDevices(getCalls: () => DeviceCalls, now: () => number = getNow) {
  const asked = ref<DeviceInfo | undefined>(undefined)
  const problem = ref('')
  let timer: ReturnType<typeof setInterval> | undefined
  const seenAt = localStorage.getItem(SEEN_KEY) ?? ''
  const joined = computed(() =>
    listJoinedDevices(getCalls().list.value, seenAt, now()).map((device) =>
      (device.isAddedWithWords ? WORDS.deviceJoinedWithWords : WORDS.deviceJoined)(
        device.name,
        formatLongDate(device.addedAt, 'en'),
      ),
    ),
  )

  const refresh = (): void => {
    runInBackground(getCalls().load(), () => undefined)
  }

  const confirmRevoke = async (): Promise<void> => {
    const device = asked.value
    asked.value = undefined
    if (device === undefined) return
    const answer = await getCalls().revoke(device.fingerprint)
    problem.value = answer.ok ? '' : answer.error
  }

  onMounted(() => {
    refresh()
    timer = setInterval(refresh, REFRESH_MS)
  })

  onBeforeUnmount(() => {
    if (timer !== undefined) clearInterval(timer)
    const latest = getLatestLink(getCalls().list.value, seenAt)
    if (latest !== '') localStorage.setItem(SEEN_KEY, latest)
  })

  return { asked, problem, joined, refresh, confirmRevoke }
}
