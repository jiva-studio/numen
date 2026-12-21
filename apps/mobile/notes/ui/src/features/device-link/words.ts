/** The words of the link of a device to the identity by a QR code, as the desktop says them. */
import type { LinkReason } from '@/entities/identity'

export const WORDS = {
  linkNewDevice: 'Link a new device',
  useExisting: 'Use existing',
  linkQr: 'QR code',
  hostStep: 'On the other device, choose Use existing and scan this code.',
  joinHint: 'Scan the code shown on your other device.',
  cameraStarting: 'Starting the camera',
  cameraName: 'Camera',
  rejectedCode: 'This code is not a link of Numen.',
  cameraFailure: {
    denied: 'The camera is not allowed.',
    missing: 'No camera found.',
    busy: 'The camera is used by another program.',
    failed: 'The camera did not open.',
  },
  stalled: 'Numen Account server is unavailable. Try again later.',
  approve: 'Link device',
  decline: "Don't link",
  join: 'Use identity',
  compare: 'Compare this fingerprint with the one the new device shows.',
  joinQuestion: (account: string): string => `Use identity ${account} on this device?`,
  linked: (name: string): string => (name === '' ? 'Device linked' : `${name} linked`),
  reason: (reason: LinkReason | undefined): string => {
    switch (reason) {
      case 'declined':
        return 'The new device was declined.'
      case 'deviceHasIdentity':
        return 'This device has an identity.'
      case 'cancelled':
        return 'The link was cancelled.'
      case 'expired':
        return 'The link ran out of time.'
      case 'staleChain':
        return 'The identity changed while linking. Try again.'
      default:
        return 'The link failed.'
    }
  },
} as const
