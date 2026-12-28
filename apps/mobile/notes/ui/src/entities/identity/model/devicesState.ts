import { shallowRef, type ShallowRef } from 'vue'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import type { PhoneDevice } from '../lib/devices'

const SEEN_KEY = 'devices.seenAt'
const DISMISSED_KEY = 'devices.dismissed'

/**
 * The devices listed last, when the person last left the page that lists them, undefined while it was not read, the
 * fingerprints of the joined devices the person dismissed, and those of the devices whose failed removal was reported.
 */
export interface DevicesState {
  readonly list: KnownValue<readonly PhoneDevice[]>
  readonly seenAt: ShallowRef<string | undefined>
  readonly dismissed: ShallowRef<readonly string[]>
  readonly reportedRemovals: Set<string>
}

export const createDevicesState = (): DevicesState => ({
  list: createKnownValue<readonly PhoneDevice[]>([]),
  seenAt: shallowRef(),
  dismissed: shallowRef([]),
  reportedRemovals: new Set(),
})

/** Reads when the page of the devices was last left and what was dismissed, once in the life of the state. */
export async function readSeenAt(
  { seenAt, dismissed }: DevicesState,
  preferences: DevicePreferences,
): Promise<void> {
  if (seenAt.value !== undefined) return
  const stored = await preferences.getItem(SEEN_KEY)
  const listed = await preferences.getItem(DISMISSED_KEY)
  dismissed.value = [...new Set([...dismissed.value, ...(listed?.split('\n') ?? [])])]
  seenAt.value ??= stored ?? ''
}

/** Records on this phone when the page of the devices was left. */
export async function writeSeenAt(
  state: DevicesState,
  preferences: DevicePreferences,
  time: string,
): Promise<void> {
  state.seenAt.value = time
  await preferences.setItem(SEEN_KEY, time)
}

/** Records on this phone that the person dismissed the joined device. */
export async function writeDismissedDevice(
  { dismissed }: DevicesState,
  preferences: DevicePreferences,
  fingerprint: string,
): Promise<void> {
  dismissed.value = [...dismissed.value, fingerprint]
  await preferences.setItem(DISMISSED_KEY, dismissed.value.join('\n'))
}
