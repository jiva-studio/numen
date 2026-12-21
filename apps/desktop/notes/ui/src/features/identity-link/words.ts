/** The words of the devices and of the link of a device. */
export const WORDS = {
  devices: 'Devices',
  deviceLinkNew: 'Link a new device',
  deviceJoin: 'Use existing',
  deviceThis: 'This device',
  deviceMenu: (name: string) => `Actions for ${name}`,
  deviceLinked: (date: string) => (date === '' ? 'Linked' : `Linked ${date}`),
  deviceRemoved: (by: string, date: string) =>
    by === '' ? `Removed with the recovery words ${date}` : `Removed by ${by} ${date}`,
  deviceJoined: (name: string, date: string) =>
    `${name} joined the identity ${date}. If it was not you, restore with the recovery words.`,
  deviceJoinedWithWords: (name: string, date: string) =>
    `${name} joined the identity with the recovery words ${date}. If it was not you, someone has your recovery words.`,
  deviceRevoke: 'Remove',
  deviceRevokeTitle: 'Remove this device?',
  deviceRevokeWarning: (name: string, fingerprint: string) =>
    `${name} (${fingerprint}) will lose access. The files on the device stay.`,
  deviceRevokeCancel: 'Cancel',
  deviceRemoving: 'Removing…',
  deviceSignedOut: 'Signed out, removal pending',
  deviceRemovalNeedsAccount: 'Removing a device needs Numen Account',
  deviceRemovalHeld:
    'To remove this device, turn on Numen Sync here, or remove it from a device where Numen Sync is on',
  deviceRemovalFailed: (reason: string) =>
    reason === '' ? 'The device was not removed.' : `The device was not removed: ${reason}`,
  linkQr: 'QR code',
  linkPaste: 'Link from the other device',
  linkUse: 'Use link',
  linkPasteInstead: 'Paste link',
  linkCopy: 'Copy link',
  linkCopied: 'Copied',
  linkApprove: 'Link device',
  linkDecline: "Don't link",
  linkJoin: 'Use identity',
  linkCancel: 'Cancel',
  linkClose: 'Close',
  linkJoinTitle: 'Use existing',
  linkHostTitle: 'Link a device',
  linkJoinHint: 'Scan the code shown on your other device.',
  linkJoinPasteHint: 'Paste the link shown on your other device.',
  linkHostSteps: [
    'On the other device, choose Use existing and scan this code.',
    'Approve the other device here.',
  ],
  linkRejectedCode: 'This code is not a link of Numen.',
  linkPreparingTitle: 'Preparing the link',
  linkPreparingDetail: 'Waiting for the account server. This takes a few seconds.',
  linkStalledTitle: 'The link did not start',
  linkStalled: 'Numen Account server is unavailable. Try again later.',
  linkRefusedTitle: 'The link did not start',
  linkWaitingTitle: 'Waiting for the other device',
  linkWaitingDetail: 'Keep this window open until the other device answers.',
  linkLinkingTitle: 'Linking the device',
  linkLinkingDetail: 'The keys of the identity are being passed on.',
  linkDoneTitle: 'The device is linked',
  linkDoneDetail: 'It has the identity now.',
  linkFailedTitle: 'The link failed',
  linkLinked: (name: string) => (name === '' ? 'Device linked' : `${name} linked`),
  linkTryAgain: 'Try again',
  linkDone: 'Done',
  linkDeviceName: 'Device name',
  linkDeviceFingerprint: 'Device fingerprint',
  linkCompare: 'Compare this fingerprint with the one the new device shows.',
  linkJoinQuestion: (account: string) => `Use identity ${account} on this device?`,
  linkReason: (reason: string | undefined): string => {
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
