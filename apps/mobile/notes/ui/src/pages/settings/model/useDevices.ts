/**
 * The devices of the identity on the Account page, each with the line under its name, the removal of one, and the
 * deletion of the identity from this phone, after which the identity is read again. One runs at a time; a failure is
 * `problem`. `joined` are the notes of the devices that joined the identity since the page was last left, which
 * `markSeen` records on this phone.
 */
import { computed, ref, shallowRef } from 'vue'
import type { Result } from '@numen/result'
import { formatDay, getNow } from '@numen/ui'
import type { IdentityApi, PhoneDevice } from '@/entities/identity'
import { createDevicePreferences, type DevicePreferences } from '@/shared/api/devicePreferences'
import { getLatestLink, listJoinedDevices } from '../lib/joined'
import { WORDS } from '../words'

/** A device of the identity as the Account page shows it. */
export interface DeviceRow {
  readonly name: string
  readonly fingerprint: string
  readonly detail: string
  readonly isThis: boolean
  readonly isRemovable: boolean
}

function getDetail(device: PhoneDevice, now: number): string {
  if (device.isThis) return WORDS.thisDevice
  if (device.isRevoked) return WORDS.deviceRemoved
  if (device.removal === 'failed') return WORDS.deviceRemovalFailed(device.removalDetail)
  if (device.removal !== 'none') return WORDS.deviceRemoving
  return WORDS.deviceLinked(formatDay(device.addedAt, now))
}

const SEEN_KEY = 'devices.seenAt'

export function useDevices(
  identity: IdentityApi,
  reloadIdentity: () => Promise<void>,
  preferences: DevicePreferences = createDevicePreferences(),
  now: () => number = getNow,
) {
  const devices = shallowRef<readonly PhoneDevice[]>([])
  const seenAt = shallowRef<string | undefined>()
  const problem = ref('')
  const isBusy = ref(false)
  const rows = computed<readonly DeviceRow[]>(() =>
    devices.value.map((device) => ({
      name: device.name,
      fingerprint: device.fingerprint,
      detail: getDetail(device, now()),
      isThis: device.isThis,
      isRemovable: !device.isThis && !device.isRevoked && device.removal === 'none',
    })),
  )

  const joined = computed<readonly string[]>(() =>
    seenAt.value === undefined
      ? []
      : listJoinedDevices(devices.value, seenAt.value, now()).map((device) =>
          (device.isAddedWithWords ? WORDS.deviceJoinedWithWords : WORDS.deviceJoined)(
            device.name,
            formatDay(device.addedAt, now()),
          ),
        ),
  )

  async function load(): Promise<void> {
    const listed = await identity.devices.list()
    if (listed.ok) devices.value = listed.value
    else problem.value = listed.error
    seenAt.value ??= (await preferences.getItem(SEEN_KEY)) ?? ''
  }

  async function markSeen(): Promise<void> {
    if (seenAt.value === undefined) return
    seenAt.value = getLatestLink(devices.value, seenAt.value)
    await preferences.setItem(SEEN_KEY, seenAt.value)
  }

  async function run(step: () => Promise<Result<undefined, string>>, after: () => Promise<void>): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    problem.value = ''
    try {
      const done = await step()
      if (!done.ok) problem.value = done.error
      await after()
    } finally {
      isBusy.value = false
    }
  }

  return {
    rows,
    joined,
    problem,
    load,
    markSeen,
    remove: (fingerprint: string): Promise<void> => run(() => identity.devices.revoke(fingerprint), load),
    deleteIdentity: (): Promise<void> => run(() => identity.delete(), reloadIdentity),
  }
}

export type Devices = ReturnType<typeof useDevices>
