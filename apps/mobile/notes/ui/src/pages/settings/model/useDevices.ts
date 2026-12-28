/**
 * The devices of the identity on the Account page, each with the line under its name, the removal of one, and the
 * deletion of the identity from this phone, after which the identity is read again. One runs at a time, and one
 * that failed is reported to `onFailure`; why the devices could not be listed is `problem`. `joined` are the notes of the devices that joined the identity since the page was last left, which
 * `markSeen` records on this phone.
 */
import { computed, ref } from 'vue'
import type { Result } from '@numen/result'
import { formatDay, getDateLocale, getNow } from '@numen/ui'
import {
  createDevicesState,
  readSeenAt,
  writeSeenAt,
  type DevicesState,
  type IdentityApi,
  type PhoneDevice,
} from '@/entities/identity'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { getLatestLink, listJoinedDevices } from '../lib/joined'

/** A device of the identity as the Account page shows it. */
export interface DeviceRow {
  readonly name: string
  readonly fingerprint: string
  readonly detail: string
  readonly isThis: boolean
  readonly isRemovable: boolean
}

function getDetail(device: PhoneDevice, now: number): string {
  if (device.isThis) return t('settings.devices.this')
  if (device.isRevoked) return t('settings.devices.removed')
  if (device.removal === 'failed') return t('settings.devices.removalFailed', { reason: device.removalDetail })
  if (device.removal !== 'none') return t('settings.devices.removing')
  return t('settings.devices.linked', { date: formatDay(device.addedAt, now, getDateLocale()) })
}

export function useDevices(
  identity: IdentityApi,
  {
    reloadIdentity,
    onFailure = () => undefined,
  }: {
    readonly reloadIdentity: () => Promise<void>
    readonly onFailure?: (failure: ActionFailure) => void
  },
  preferences: DevicePreferences,
  state: DevicesState = createDevicesState(),
) {
  const { seenAt } = state
  const devices = state.list.current
  const problem = ref('')
  const reportFailed = createFailureReporter(onFailure)
  const isBusy = ref(false)
  const rows = computed<readonly DeviceRow[]>(() =>
    devices.value.map((device) => ({
      name: device.name,
      fingerprint: device.fingerprint,
      detail: getDetail(device, getNow()),
      isThis: device.isThis,
      isRemovable: !device.isThis && !device.isRevoked && device.removal === 'none',
    })),
  )

  const joined = computed<readonly string[]>(() =>
    seenAt.value === undefined
      ? []
      : listJoinedDevices(devices.value, seenAt.value, getNow()).map((device) =>
          t(device.isAddedWithWords ? 'settings.devices.joinedWithWords' : 'settings.devices.joined', {
            name: device.name,
            date: formatDay(device.addedAt, getNow(), getDateLocale()),
          }),
        ),
  )

  async function load(): Promise<void> {
    const listed = await state.list.update(() => identity.devices.list())
    problem.value = listed.ok ? '' : listed.error
    await readSeenAt(state, preferences)
  }

  async function markSeen(): Promise<void> {
    if (seenAt.value === undefined) return
    await writeSeenAt(state, preferences, getLatestLink(devices.value, seenAt.value))
  }

  async function run(
    title: string,
    step: () => Promise<Result<undefined, string>>,
    after: () => Promise<void>,
  ): Promise<void> {
    if (isBusy.value) return
    isBusy.value = true
    try {
      const done = await step()
      if (!done.ok) reportFailed(title, done.error)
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
    remove: (device: DeviceRow): Promise<void> =>
      run(t('settings.devices.notRemoved', { name: device.name }), () => identity.devices.revoke(device.fingerprint), load),
    deleteIdentity: (): Promise<void> => run(t('settings.identity.notDeleted'), () => identity.delete(), reloadIdentity),
  }
}

export type Devices = ReturnType<typeof useDevices>
