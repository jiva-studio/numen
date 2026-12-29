/**
 * The devices of the identity on the Account page, each with the day it was linked, the removal of one, and the
 * deletion of the identity from this phone, after which the identity is read again. One runs at a time, and one
 * that failed is reported to `onFailure`, once for a removal that the server failed; why the devices could not be
 * listed is `problem`. The devices are read again while a removal is under way. `useJoinedDevices` adds the devices that
 * joined the identity.
 */
import { computed, ref } from 'vue'
import type { Result } from '@numen/result'
import type { Timer } from '@numen/mobile-ui'
import { formatDay, getDateLocale, getNow } from '@numen/ui'
import {
  createDevicesState,
  readSeenAt,
  type DevicesState,
  type IdentityApi,
  type PhoneDevice,
} from '@/entities/identity'
import type { DevicePreferences } from '@/shared/api/devicePreferences'
import { logFailure } from '@/shared/api/errors'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'
import { takeFailedRemovals } from '../lib/removals'
import { useJoinedDevices } from './useJoinedDevices'
import { useRemovalRefresh } from './useRemovalRefresh'

/** A device of the identity as the Account page shows it. `problem` says that it was removed, or could not be. */
export interface DeviceRow {
  readonly name: string
  readonly fingerprint: string
  readonly linked: string
  readonly problem: string
  readonly isThis: boolean
  readonly isRemovable: boolean
  readonly isRemoving: boolean
}

function getProblem(device: PhoneDevice): string {
  if (device.isRevoked) return t('settings.devices.removed')
  return device.removal === 'failed' ? t('settings.devices.removalFailed') : ''
}

function createDeviceRow(device: PhoneDevice): DeviceRow {
  return {
    name: device.name,
    fingerprint: device.fingerprint,
    linked: t('settings.devices.linked', {
      date: formatDay(device.addedAt, getNow(), getDateLocale()),
    }),
    problem: getProblem(device),
    isThis: device.isThis,
    isRemovable: !device.isThis && !device.isRevoked && device.removal === 'none',
    isRemoving: !device.isRevoked && device.removal !== 'none' && device.removal !== 'failed',
  }
}

export function useDevices(
  identity: IdentityApi,
  {
    reloadIdentity,
    onFailure = () => undefined,
    timer,
  }: {
    readonly reloadIdentity: () => Promise<void>
    readonly onFailure?: (failure: ActionFailure) => void
    readonly timer?: Timer
  },
  preferences: DevicePreferences,
  state: DevicesState = createDevicesState(),
) {
  const devices = state.list.current
  const problem = ref('')
  const reportFailed = createFailureReporter(onFailure)
  const isBusy = ref(false)
  const rows = computed(() => devices.value.map(createDeviceRow))

  const refreshRemoval = useRemovalRefresh(
    () => rows.value.some(({ isRemoving }) => isRemoving),
    load,
    timer,
  )

  async function load(): Promise<void> {
    const listed = await state.list.update(() => identity.devices.list())
    problem.value = listed.ok ? '' : listed.error
    refreshRemoval()
    await readSeenAt(state, preferences)
    for (const { name, removalDetail } of takeFailedRemovals(
      devices.value,
      state.reportedRemovals,
    )) {
      logFailure(removalDetail)
      onFailure({ title: t('settings.devices.notRemoved', { name }), reason: '' })
    }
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

  const { joined, markSeen, dismissJoined } = useJoinedDevices(state, preferences)

  return {
    rows,
    joined,
    dismissJoined,
    problem,
    load,
    markSeen,
    remove: (device: DeviceRow): Promise<void> =>
      run(
        t('settings.devices.notRemoved', { name: device.name }),
        () => identity.devices.revoke(device.fingerprint),
        load,
      ),
    deleteIdentity: (): Promise<void> =>
      run(t('settings.identity.notDeleted'), () => identity.delete(), reloadIdentity),
  }
}

export type Devices = ReturnType<typeof useDevices>
