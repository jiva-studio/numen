import { PLUGIN_WORDS } from '@numen/plugin-manager'

/** UI copy of the settings tab: group headings, setting titles and descriptions. */
// Stryker disable StringLiteral: interface copy that code never compares
export const WORDS = {
  ...PLUGIN_WORDS,
  processDetails: 'Details',
  /** Shown in place of the settings file path until the path is known. */
  file: 'numen.json in the configuration folder',
  /** The button of the fix of a health item that names no title of its own. */
  healthAction: 'Fix',
  /** The identity section of the page of identity and licenses. */
  identitySection: 'Identity',
  identityNoneTitle: 'Your identity lives on this computer',
  restoreNeedsAccount: 'Restoring needs Numen Account',
  identityNoneDetail:
    'No email and no password. Your devices recognize each other by it, and your subscription belongs to it. When you create it, write down the 12 recovery words.',
  identityCreate: 'Create identity',
  moreActions: 'More actions',
  identityRestore: 'Restore',
  identityRestoreFromWords: 'Recovery words',
  identityRestoreFromWordsDetail: 'Type the 12 words',
  identityRestoreKit: 'Recovery kit',
  identityRestoreScanDetail: 'Scan the QR codes of two sheets',
  identityRestoreTypeDetail: 'Type the words of two sheets',
  identityJoin: 'Use existing',
  identityLinkDevice: 'Link a new device',
  identityLinkNeedsAccount: 'Turn on the Numen Account plugin to link a device.',
  identityAccount: 'Identity fingerprint',
  identityAccountDetail: 'Compare it when you link a device',
  identityThisDevice: 'This device',
  identityDevices: 'Devices',
  identityDeviceLinked: (date: string) => (date === '' ? 'Linked' : `Linked ${date}`),
  identityDelete: 'Delete identity',
  identityDeleteTitle: 'Delete the identity from this device?',
  identityDeleteWarning:
    'Numen removes the key of this identity from this device. Your vaults and notes stay here, and the other devices linked to this identity keep it. To bring it back, link this device again from one of them, or enter the 12 words or the two sheets of the recovery kit. Without them this identity cannot be restored.',
  identityDeleteConfirm: 'Delete',
  identityDeleteCancel: 'Cancel',
  identityDeleteClose: 'Close',
  kitSaved: 'Recovery kit saved',
  wordsChecked: 'Recovery words checked',
  replaceTitle: 'Replace the identity of this device?',
  replaceText:
    'The identity of this device has no backup. Its free use of Numen Compute goes with it.',
  replaceConfirm: 'Replace',
  replaceCancel: 'Cancel',
  deviceRevokedNotice: 'This device was revoked',
  deviceDeleteRevoked: 'Delete identity from this device',
  /** The page of identity and licenses while it reads how the keys are kept. */
  identityLoading: 'Loading…',
  /** The page of licenses. */
  licensesEmpty: 'No licenses declared.',
  licensesEmptyDetail:
    'Add a plugin with a subscription or license key to manage its license here.',
}
