/**
 * The device list kept fresh while it is on the screen, the question before a revoke, and the notes of the devices that
 * joined the identity since the list was last on the screen, which leaving it records in the storage of this window.
 */
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { formatDay, getDateLocale, getNow, runInBackground } from '@numen/ui'
import type { DeviceInfo } from '@/entities/identity'
import { getLatestLink, listJoinedDevices } from '../lib/joined'
import { t } from '@/shared/lib/t'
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
      t(device.isAddedWithWords ? 'devices.joinedWithWords' : 'devices.joined', {
        name: device.name,
        date: formatDay(device.addedAt, now(), getDateLocale()),
      }),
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
