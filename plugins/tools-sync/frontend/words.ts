// Stryker disable StringLiteral: interface copy
const SUPPORT_EMAIL = 'support@numen.md'

function getWaitText(seconds: number): string {
  if (seconds <= 0) {
    return ''
  }
  if (seconds < 3600) {
    const minutes = Math.ceil(seconds / 60)
    return ` Try again in ${minutes === 1 ? 'a minute' : `${minutes} minutes`}.`
  }
  if (seconds < 48 * 3600) {
    return ` Try again in ${Math.ceil(seconds / 3600)} hours.`
  }
  return ` Try again in ${Math.ceil(seconds / 86_400)} days.`
}

const PLAN_FITS: Readonly<Record<string, readonly string[]>> = {
  '10 GB': ['≈ 1,000 PDF books', '170 hours of lectures', '7 hours of video'],
  '100 GB': ['≈ 10,000 PDF books', '1,700 hours of lectures', '70 hours of video'],
  '250 GB': ['≈ 25,000 PDF books', '4,300 hours of lectures', '170 hours of video'],
}

export const WORDS = {
  selectEmpty: 'No choices',
  syncingLabel: 'Syncing…',
  statusSyncing: 'Syncing',
  statusPaused: 'Paused',
  statusNotSyncing: 'Not syncing',
  notSyncingDetail: (reason: string): string => `Not syncing: ${reason}`,
  syncProgress: (synced: string, total: string): string => `${synced} of ${total}`,
  cloudNotListed: (reason: string): string => `The cloud vaults could not be listed: ${reason}`,
  syncProgressName: 'Sync progress',
  syncingDetail: 'Synchronizing vault…',
  syncedLabel: 'Synced',
  syncedDetail: 'Vault is synchronized.',
  subscriptionTitle: 'Numen Sync',
  subscriptionLoading: 'Loading the subscription…',
  noSubscriptionText:
    'Sync your vaults between your devices. Pick the storage you need, change it any time.',
  haveKey: 'I have a key',
  startTitle: 'Sync your vaults between your devices',
  startText:
    'Your notes, files and settings on every device. Pick the storage you need, change it any time.',
  choosePlanTitle: 'Choose a plan',
  plansLoading: 'Loading the plans…',
  recommended: 'Recommended',
  planFits: PLAN_FITS,
  planIncludes: [
    {
      title: 'End-to-end encrypted',
      text: 'Only your devices can read your notes. The server never sees them.',
    },
    {
      title: 'Unlimited devices',
      text: 'Every computer with your identity keeps the same vaults.',
    },
    {
      title: 'Privacy first',
      text: 'The sync server stores no email and no name. The subscription belongs to your identity.',
    },
    {
      title: 'Your notes stay yours',
      text: 'Cancel any time. Nothing on your computers is deleted.',
    },
  ],
  subscribe: 'Subscribe',
  licenseKey: 'License key',
  keyIntro:
    'Bought Numen Sync on the website? Enter the license key shown after the payment to link the subscription to your identity.',
  aboutKeys: 'About license keys',
  keyDocsUrl: 'https://docs.numen.md/subscribe-sync/',
  lostKey: 'Lost your key?',
  lostKeyUrl: 'https://numen.md/sync/key',
  keyPlaceholder: 'XXXXX-XXXXX-XXXXX-XXXXX-XXXXX',
  unlinkKey: 'Unlink key',
  unlinkKeyQuestion: 'Unlink the key?',
  unlinkKeyText:
    'This key stops paying for Numen Sync on your account. Then the vaults in the cloud can only be read; the cloud deletes them 60 days later unless you add a plan or a key.',
  unlinkKeyStays: 'The key stays valid: you can link it again.',
  billingRow: 'Billing',
  paidByKeyOwner: 'Paid and managed by the owner of the license key',
  activeUntil: 'Active until',
  deleteMemberKey:
    'Your key is released and can be linked to another identity. The buyer’s subscription continues.',
  linkKey: 'Link key',
  linkingKey: 'Linking…',
  noSubscriptionHereText: 'This identity has no subscription.',
  keyIsEmpty: 'Enter the license key.',
  noSuchKey:
    'No subscription has this key. Check the key. A purchase can take a minute to arrive: try again shortly.',
  keyUsed: 'This key is already used by another identity.',
  alreadySubscribed: 'This identity already has a subscription.',
  paymentReversed: 'The payment for this key was refunded. The key cannot be linked.',
  tooManyAttempts: (seconds: number): string =>
    `The key cannot be linked now.${getWaitText(seconds)} To ask us to clear the limit, write to ${SUPPORT_EMAIL} with the Paddle transaction ID or the email address used at checkout.`,
  billingUnavailable: 'This sync server does not sell subscriptions.',
  renews: 'Renews',
  ends: 'Ends',
  endsDate: (date: string): string => `${date}. Nothing more is charged.`,
  wontRenew: 'Won’t renew',
  renew: 'Renew',
  planRow: 'Plan',
  storageRow: 'Storage',
  storageDetail: 'Space used by your synced vaults',
  perMonth: '/ month',
  pricePerMonth: (price: string): string => `${price} / month`,
  billedMonthly: 'billed monthly',
  billedYearly: 'billed yearly',
  billedYearlyPrice: (price: string): string => `billed ${price} yearly`,
  billingPeriod: 'Billing period',
  monthly: 'Monthly',
  yearly: 'Yearly',
  saveShare: (percent: number): string => `Save ${percent}%`,
  planName: (size: string, isYearly: boolean): string =>
    `${size} ${isYearly ? 'yearly' : 'monthly'}`,
  paymentFailed: 'Payment failed',
  paymentFailedText: (writesEnd: string): string =>
    `The payment did not go through. Changes keep syncing until ${writesEnd}; update the payment method to keep syncing.`,
  updatePaymentMethod: 'Update payment method',
  readOnly: 'Read only',
  readOnlyText: (deleteAt: string): string =>
    `Changes stay on this device. The cloud deletes your synced vaults on ${deleteAt}.`,
  endedPlan: (line: string, date: string): string =>
    date === '' ? `${line} — ended` : `${line} — ended ${date}`,
  renewPlan: (name: string): string => `Renew ${name}`,
  chooseAnotherPlan: 'Choose another plan',
  deleted: 'Deleted',
  deletedText: 'The cloud deleted your vaults. Buy a subscription to sync again.',
  noIdentityText:
    'Sync your vaults between your devices. Notes and files are encrypted on your devices before they leave them.',
  changePlan: 'Change plan',
  currentPlan: 'Current plan',
  switchQuestion: (name: string): string => `Switch to ${name}?`,
  switchTo: (name: string): string => `Switch to ${name}`,
  cancelSwitch: 'Cancel',
  nowFact: 'Now',
  newPlanFact: 'New plan',
  chargedNowFact: 'Charged now',
  chargedNowText: 'The difference for the rest of this period, to the card on file',
  nextInvoiceFact: 'Next invoice',
  nextInvoiceText: 'The adjustment will be applied to your next invoice',
  usagePercentName: 'Space used',
  moreActions: 'More actions',
  manageSubscription: 'Manage subscription',
  deleteCloudData: 'Delete cloud data',
  exportAccountData: 'Export identity data',
  exportFileName: 'Numen Sync identity data.json',
  exportDialogTitle: 'Save identity data',
  exportUnavailable: 'This window cannot save files.',
  exportFailed: (reason: string): string => `Could not save the file: ${reason}`,
  deleteQuestion: 'Delete cloud data',
  deleteWhen: 'The cloud copies of your vaults are deleted now. They cannot be restored.',
  deleteLocal: 'Your notes stay on your devices.',
  deleteSubscription: 'Your subscription is cancelled now and is not charged again.',
  deleteConfirm: 'Delete cloud data',
  deleteCancel: 'Cancel',
  cloudDataDeletedBadge: 'Deleted',
  cloudDataDeletedText: 'The cloud data of this identity is deleted. Syncing is stopped.',
  cloudFull:
    'Cloud storage is full: changes stay on this device. Move to a larger plan to keep syncing.',
  waitingForPayment: 'Finish the payment in your browser. This card updates by itself.',
  changingPlan: 'Changing the plan…',
  pageNotOpened: {
    notWebAddress: 'The page has an address the browser cannot open.',
    openFailed: 'The browser did not open the page.',
    permissionDenied: 'Numen Sync may not open the browser.',
  },
  stopWaiting: 'Cancel',
  noPlans: 'The sync server sells no plans.',
  plansNotLoaded: (reason: string): string => `The plans could not be loaded: ${reason}`,
  serverAway: 'The sync server is not available.',
  subscriptionNotRead: (reason: string): string =>
    reason === ''
      ? 'The subscription could not be read.'
      : `The subscription could not be read: ${reason}`,
  openSettings: 'Open the settings',
  paymentNotSeen: 'The payment is not seen yet. Open this page again after you pay.',
  vaultsTitle: 'Synced vaults',
  close: 'Close synced vaults',
  noVaultsTitle: 'No vault is synced yet',
  noVaultsText:
    'Right-click the top folder of a vault in the file tree and choose Sync this vault.',
  noLocalVaultTitle: 'No vault on this device yet',
  noLocalVaultText:
    'Numen Sync needs a vault on this device first. Create one, then sync it or get a vault from your cloud into it.',
  createVault: 'Create vault',
  getFromCloud: 'Get a vault from the cloud',
  getFromCloudText: 'Pick a vault from your cloud and an empty vault on this device to hold it.',
  cloudVault: 'Vault in the cloud',
  deviceVault: 'Vault on this device',
  noDeviceVault: 'Every vault on this device is synced. Create an empty vault first.',
  getVault: 'Get vault',
  cancel: 'Cancel',
  closeDialog: 'Close',
  backupFirstTitle: 'Back up your identity first',
  backupFirstText:
    'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.',
  backupDownloadKit: 'Download recovery kit',
  backupCheckWords: 'Check the words',
  openIdentity: 'Open Identity and licenses',
  notesDiffer: (count: number): string =>
    count === 1
      ? '1 note differs from the vault in the cloud. Get it anyway?'
      : `${count} notes differ from the vault in the cloud. Get it anyway?`,
  loading: 'Loading…',
  loadFailedTitle: 'The vaults did not load',
  loadFailed: 'The vaults could not be loaded.',
  tryAgain: 'Try again',
  noIdentity: 'No identity on this device',
  createIdentity: 'Create identity',
  statusWaiting: 'Connecting…',
  statusProblem: 'Needs attention',
  stateUnreadable: 'The sync state of this vault could not be read',
  lastSync: (when: string): string => `Last sync ${when}`,
  justNow: 'just now',
  minutesAgo: (count: number): string => (count === 1 ? 'a minute ago' : `${count} minutes ago`),
  hoursAgo: (count: number): string =>
    count === 1 ? 'about an hour ago' : `about ${count} hours ago`,
  yesterday: 'yesterday',
  daysAgo: (count: number): string => `${count} days ago`,
  conflicts: (count: number): string =>
    `${count} ${count === 1 ? 'file' : 'files'} changed on two devices`,
  deletionsPausedSend: (count: number, total: number): string =>
    `${count} of ${total} files are removed here`,
  deletionsPausedApply: (count: number, total: number): string =>
    `${count} of ${total} files were removed on another device`,
  stopSyncing: 'Stop syncing',
  stopSyncingVault: 'Stop syncing this vault',
  stopSyncingQuestion: (name: string): string => `Stop syncing ${name}?`,
  stopSyncingText: 'The files stay on this device.',
  keepCloudCopy: 'Keep the cloud copy',
  deleteCloudCopy: 'Delete the cloud copy',
  deleteCloudItem: 'Delete cloud copy',
  syncToDevice: 'Sync to this device',
  deleteCloudQuestion: (name: string): string =>
    `Delete the cloud copy of ${name}? It cannot be restored.`,
  deleteCloudConfirm: 'Delete',
  deleteCloudText: 'The notes and files on your devices stay.',
  notSyncing: 'Not syncing',
  sizeInCloud: (size: string): string => `${size} in the cloud`,
  filesOnDemand: (count: number): string => `${count} ${count === 1 ? 'file' : 'files'} on demand`,
  notSyncedHere: 'This vault is not synced.',
  leaveShare: 'Leave',
  leaveTitle: 'Leave folder',
  leaveText: 'You stop receiving changes. Files stay on this device.',
  removeFiles: 'Remove the files',
  removeFilesQuestion: (name: string): string => `Remove the files of ${name}?`,
  removeFilesText: 'Every synced device removes these files too.',
  keepFiles: 'Keep the files',
  startSyncingHint: 'Click to start syncing',
  syncVaultTitle: (name: string): string => `Sync “${name}”`,
  useCloudCopy: 'Use the cloud copy',
  useCloudVault: (name: string, size: string): string => `Use “${name}” from the cloud (${size})`,
  sendAsNew: 'Send as a new vault',
  syncStarted: 'This vault is synced now.',
  syncedAlready: 'This vault is synced already.',
  syncFailed: 'This vault could not be synced. Try again in a moment.',
  rowActions: (name: string): string => `Actions for ${name}`,
} as const
