/** The devices of the identity and the link of a new one, as the core holds them. */
import { shallowRef } from 'vue'
import type { Result } from '@numen/result'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { createRemoteCalls } from '@/shared/model/remote/createRemoteCalls'
import type { DevicesApi, LinkApi } from '../api/identity'
import type { DeviceInfo, IdentityFailure, LinkInfo, LinkMode, LinkRole } from '../lib/types'
import { t } from '@/shared/lib/t'
import { describeFailure } from '../lib/describeFailure'

interface DevicesCalls {
  readonly devices: DevicesApi
  readonly link: LinkApi
}

/** `notifyRemoval` holds the report of a failed removal, apart from the message of the reads. */
export function createDeviceStore(
  api: DevicesCalls,
  notify: MessageWriter,
  notifyRemoval: MessageWriter,
) {
  const list = shallowRef<readonly DeviceInfo[]>([])
  const remote = createRemoteCalls<IdentityFailure>(
    {
      get loadFailed() {
        return t('identity.loadFailed')
      },
      describeFailure,
    },
    notify,
  )

  let reported = ''
  const reportRemoval = (devices: readonly DeviceInfo[]): void => {
    const failed = devices.filter((device) => device.removal === 'failed')
    const key = failed.map((device) => `${device.fingerprint} ${device.removalDetail}`).join('\n')
    if (key === reported) return
    reported = key
    if (failed.length === 0) return notifyRemoval('')
    notifyRemoval(t('devices.removalFailed'), 'error')
  }

  const load = async (): Promise<void> => {
    await remote.load(
      () => api.devices.listDevices(),
      (answer) => {
        if (!answer.ok) return
        list.value = answer.value
        reportRemoval(answer.value)
      },
    )
  }

  /** Runs a call that answers with a refusal or a value and returns the refusal as text. */
  const { run: ask } = remote

  const link = {
    start: (
      role: LinkRole,
      mode: LinkMode,
      text: string,
      onInvalidText?: () => void,
    ): Promise<Result<LinkInfo, string>> =>
      ask(() => api.link.startLink(role, mode, text), {
        onFailure: (failure) => {
          if (failure.error === 'linkTextInvalid') onInvalidText?.()
        },
      }),
    get: (): Promise<Result<LinkInfo, string>> => ask(() => api.link.getLink()),
    decide: (approve: boolean) => ask(() => api.link.decideLink(approve)),
    confirmJoin: (approve: boolean) => ask(() => api.link.confirmJoin(approve)),
    cancel: () => ask(() => api.link.cancelLink()),
  }

  const revoke = async (fingerprint: string): Promise<Result<undefined, string>> => {
    const answer = await ask(() => api.devices.revokeDevice(fingerprint))
    await load()
    return answer
  }

  return { list, load, revoke, link, writeMessage: notify }
}
