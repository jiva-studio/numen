/**
 * The devices that joined the identity since the Account page was last left, as items of the problem list. `markSeen`
 * records on this phone that the page was left, and `dismissJoined` dismisses one item.
 */
import { computed } from 'vue'
import { formatDay, getDateLocale, getNow } from '@numen/ui'
import {
  writeDismissedDevice,
  writeSeenAt,
  type DevicesState,
  type PhoneDevice,
} from '@/entities/identity'
import type { Problem } from '@/features/problems'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { t } from '@/shared/lib/t'
import { getLatestLink, listJoinedDevices } from '../lib/joined'

const getId = (device: PhoneDevice): string => `identity/joined/${device.fingerprint}`

function createItem(device: PhoneDevice): Problem {
  const event = { name: device.name, date: formatDay(device.addedAt, getNow(), getDateLocale()) }
  const key = device.isAddedWithWords
    ? 'settings.devices.joinedWithWords'
    : 'settings.devices.joined'
  return {
    id: getId(device),
    title: t(key, event),
    detail: t(`${key}Text`),
    tone: 'info',
    section: 'account',
  }
}

export function useJoinedDevices(state: DevicesState, preferences: DevicePreferences) {
  const { seenAt, dismissed } = state
  const devices = state.list.current

  const joined = computed<readonly Problem[]>(() =>
    seenAt.value === undefined
      ? []
      : listJoinedDevices(devices.value, seenAt.value, getNow())
          .filter((device) => !dismissed.value.includes(device.fingerprint))
          .map(createItem),
  )

  async function markSeen(): Promise<void> {
    if (seenAt.value === undefined) return
    await writeSeenAt(state, preferences, getLatestLink(devices.value, seenAt.value))
  }

  async function dismissJoined(id: string): Promise<void> {
    const device = devices.value.find((one) => id === getId(one))
    if (!device) return
    await writeDismissedDevice(state, preferences, device.fingerprint)
  }

  return { joined, markSeen, dismissJoined }
}
