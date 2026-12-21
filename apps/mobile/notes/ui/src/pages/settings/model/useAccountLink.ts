/**
 * The link of a device on the pages of the identity: "Link a new device" (`link`) shows the QR code of the phone and
 * asks about the device that scanned it; "Use existing" (`scan`) opens the camera and asks whether to use the identity
 * of the device whose code it read. Once linked the page closes; once the phone joined an identity the settings read
 * it again, and once another device joined the identity of the phone the devices are read again. Leaving the page cancels the link in the core.
 */
import { ref, watch } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { LinkApi } from '@/entities/identity'
import { useDeviceLink } from '@/features/device-link'
import type { SettingsNav } from './useSettingsNav'

export function useAccountLink(
  api: LinkApi,
  nav: SettingsNav,
  reload: { identity: () => Promise<void>; devices: () => Promise<void> },
) {
  const attempt = ref(0)
  const device = useDeviceLink(api)

  watch(
    () => device.link.value?.phase,
    async (phase) => {
      const page = nav.page.value
      if (phase !== 'linked' || (page !== 'link' && page !== 'scan')) return
      nav.back()
      await device.stop()
      await (page === 'scan' ? reload.identity() : reload.devices())
    },
  )

  async function scanAgain(): Promise<void> {
    await device.stop()
    attempt.value += 1
  }

  return {
    device,
    attempt,
    showCode: async (): Promise<void> => {
      nav.open('link')
      await device.showCode()
    },
    scan: async (): Promise<void> => {
      nav.open('scan')
      await scanAgain()
    },
    scanAgain,
    /** Ends the link as Back leaves its page. */
    leave: (): void => runInBackground(device.stop(), reportFailure),
  }
}

export type AccountLink = ReturnType<typeof useAccountLink>
