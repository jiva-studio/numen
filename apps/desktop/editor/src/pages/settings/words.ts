import { PLUGIN_WORDS } from '@numen/plugin-manager'

/** UI copy of the settings tab: group headings, setting titles and descriptions. */
// Stryker disable StringLiteral: interface copy
export const WORDS = {
  ...PLUGIN_WORDS,
  processDetails: 'Details',
  pluginStopped: 'Plugin is stopped',
  noDetails: 'No details',
  /** Shown in place of the settings file path until the path is known. */
  file: 'numen.json in the configuration folder',
  /** The button of the fix of a health item that names no title of its own. */
  healthAction: 'Fix',
  /** The identity section of the page of identity and licenses. */
  identitySection: 'Identity',
  identityNoneDetail:
    'Your identity in Numen lives on your own computer, not on our servers: there is no email and no password to remember. Your devices use it to recognize each other, and your subscription belongs to it. Numen never sees it: nobody else can read your notes.',
  identityNoneWords:
    'When you create it, you get 12 recovery words — write them down. With them you can bring the same identity to a new computer or get it back if this one is lost.',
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
  kitSaved: 'Recovery kit saved',
  deviceRevokedNotice: 'This device was revoked',
  deviceDeleteRevoked: 'Delete identity from this device',
  /** The page of licenses. */
  licensesEmpty: 'No licenses declared.',
  licensesEmptyDetail:
    'Add a plugin with a subscription or license key to manage its license here.',
}
