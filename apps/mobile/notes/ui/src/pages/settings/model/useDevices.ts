/**
 * The devices of the identity on the Account page, each with the line under its name, the removal of one, and the
 * deletion of the identity from this phone, after which the identity is read again. One runs at a time; a failure is
 * `problem`.
 */
import { computed, ref, shallowRef } from 'vue'
import type { Result } from '@numen/result'
import type { IdentityApi, PhoneDevice } from '@/entities/identity'
import { WORDS } from '../words'

/** A device of the identity as the Account page shows it. */
export interface DeviceRow {
  readonly name: string
  readonly fingerprint: string
  readonly detail: string
  readonly isThis: boolean
  readonly isRemovable: boolean
}

const SHORT_DATE = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long' })

function getDetail(device: PhoneDevice): string {
  if (device.isThis) return WORDS.thisDevice
  if (device.isRevoked) return WORDS.deviceRemoved
  if (device.removal === 'failed') return WORDS.deviceRemovalFailed(device.removalDetail)
  if (device.removal !== 'none') return WORDS.deviceRemoving
  return WORDS.deviceLinked(SHORT_DATE.format(new Date(device.addedAt)))
}

export function useDevices(identity: IdentityApi, reloadIdentity: () => Promise<void>) {
  const devices = shallowRef<readonly PhoneDevice[]>([])
  const problem = ref('')
  const isBusy = ref(false)
  const rows = computed<readonly DeviceRow[]>(() =>
    devices.value.map((device) => ({
      name: device.name,
      fingerprint: device.fingerprint,
      detail: getDetail(device),
      isThis: device.isThis,
      isRemovable: !device.isThis && !device.isRevoked && device.removal === 'none',
    })),
  )

  async function load(): Promise<void> {
    const listed = await identity.devices.list()
    if (listed.ok) devices.value = listed.value
    else problem.value = listed.error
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
    problem,
    load,
    remove: (fingerprint: string): Promise<void> => run(() => identity.devices.revoke(fingerprint), load),
    deleteIdentity: (): Promise<void> => run(() => identity.delete(), reloadIdentity),
  }
}

export type Devices = ReturnType<typeof useDevices>
