import { shallowRef, type ShallowRef } from 'vue'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { createKnownValue, type KnownValue } from '@/shared/model/knownValue'
import type { PhoneDevice } from '../lib/devices'

const SEEN_KEY = 'devices.seenAt'

/**
 * The devices listed last, when the person last left the page that lists them, undefined while it was not read, and
 * the fingerprints of the devices whose failed removal was reported.
 */
export interface DevicesState {
  readonly list: KnownValue<readonly PhoneDevice[]>
  readonly seenAt: ShallowRef<string | undefined>
  readonly reportedRemovals: Set<string>
}

export const createDevicesState = (): DevicesState => ({
  list: createKnownValue<readonly PhoneDevice[]>([]),
  seenAt: shallowRef(),
  reportedRemovals: new Set(),
})

/** Reads when the page of the devices was last left, once in the life of the state. */
export async function readSeenAt(
  { seenAt }: DevicesState,
  preferences: DevicePreferences,
): Promise<void> {
  if (seenAt.value !== undefined) return
  const stored = await preferences.getItem(SEEN_KEY)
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
