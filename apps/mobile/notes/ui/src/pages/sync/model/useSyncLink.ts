import { ref, watch } from 'vue'
import type { LinkApi } from '@/entities/identity'
import { useDeviceLink } from '@/features/device-link'

/** Which link the screen shows: none, the QR code of this phone, or the camera that reads the code of another device. */
type SyncLinkMode = 'none' | 'show' | 'scan'

/**
 * The link of a device on the Numen Sync screen: "Link a new device" shows the QR code of the phone, "Use existing"
 * opens the camera. Once the phone joined the identity of the other device the screen reads the identity again.
 */
export function useSyncLink(api: LinkApi, onJoined: () => Promise<void>) {
  const mode = ref<SyncLinkMode>('none')
  const attempt = ref(0)
  const device = useDeviceLink(api)

  async function close(): Promise<void> {
    mode.value = 'none'
    await device.stop()
  }

  watch(
    () => device.link.value?.phase,
    async (phase) => {
      if (phase !== 'linked' || mode.value !== 'scan') return
      await close()
      await onJoined()
    },
  )

  return {
    mode,
    attempt,
    device,
    async showCode(): Promise<void> {
      mode.value = 'show'
      await device.showCode()
    },
    async scan(): Promise<void> {
      await device.stop()
      attempt.value += 1
      mode.value = 'scan'
    },
    close,
  }
}

export type SyncLink = ReturnType<typeof useSyncLink>
