// Stryker disable StringLiteral: interface copy that code never compares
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

/** What the monthly allowance of Numen Compute of a plan comes to, spent on one of the two. */
const PLAN_GIVES: Readonly<Partial<Record<string, readonly string[]>>> = {
  Light: ['≈ 100 agent questions', 'or 1 hour of speech to text'],
  Pro: ['≈ 600 agent questions', 'or 5 hours of speech to text'],
  Max: ['≈ 1,500 agent questions', 'or 14 hours of speech to text'],
  Ultra: ['≈ 3,500 agent questions', 'or 32 hours of speech to text'],
}

export const WORDS = {
  subscriptionTitle: 'Subscription',
  subscriptionLoading: 'Loading the subscription…',
  noSubscriptionText:
    'Your vaults on all your devices, with the Numen agent and speech to text. Change the plan any time.',
  haveKey: 'I have a key',
  startTitle: 'One plan for sync, agent and speech',
  startText:
    'Your notes, files and settings on every device, with the Numen agent and speech to text. Change the plan any time.',
  choosePlanTitle: 'Choose a plan',
  plansLoading: 'Loading the plans…',
  recommended: 'Recommended',
  planGives: PLAN_GIVES,
  planStorage: (size: string): string => `${size} of storage`,
  planIncludes: [
    {
      title: 'End-to-end encrypted sync',
      text: 'Only your devices can read the vaults in the cloud.',
    },
    {
      title: 'Agent and speech to text',
      text: 'The Numen agent, transcription and search by meaning share one monthly allowance.',
    },
    {
      title: 'Unlimited devices',
      text: 'Every device with your identity keeps the same vaults.',
    },
    {
      title: 'Privacy first',
      text: 'The account server stores no email and no name. The subscription belongs to your identity.',
    },
    {
      title: 'Your notes stay yours',
      text: 'Cancel any time. Nothing on your computers is deleted.',
    },
  ],
  subscribe: 'Subscribe',
  licenseKey: 'License key',
  keyIntro:
    'Bought a plan on the website? Enter the license key shown after the payment to link the subscription to your identity.',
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
  noSuchKey: `No subscription has this key. Check the key. If it is right, write to ${SUPPORT_EMAIL}.`,
  keyUsed: 'This key is already used by another identity.',
  alreadySubscribed: 'This identity already has a subscription.',
  paymentReversed: 'The payment for this key was refunded. The key cannot be linked.',
  billingUnavailable: 'This account server does not sell subscriptions.',
  tooManyAttempts: (seconds: number): string =>
    `The key cannot be linked now.${getWaitText(seconds)} To ask us to clear the limit, write to ${SUPPORT_EMAIL} with the Paddle transaction ID or the email address used at checkout.`,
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
  saveUpToShare: (percent: number): string => `Save up to ${percent}%`,
  planName: (name: string, isYearly: boolean): string =>
    `${name} ${isYearly ? 'yearly' : 'monthly'}`,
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
    permissionDenied: 'Numen Account may not open the browser.',
  },
  stopWaiting: 'Cancel',
  noPlans: 'The account server sells no plans.',
  plansNotLoaded: (reason: string): string => `The plans could not be loaded: ${reason}`,
  serverAway: 'The account server is not available.',
  subscriptionNotRead: (reason: string): string =>
    reason === ''
      ? 'The subscription could not be read.'
      : `The subscription could not be read: ${reason}`,
  openSettings: 'Open the settings',
  paymentNotSeen: 'The payment is not seen yet. Open this page again after you pay.',
  cancel: 'Cancel',
  closeDialog: 'Close',
  backupFirstTitle: 'Back up your identity first',
  backupFirstText:
    'Numen Sync and subscriptions belong to your identity. Without a backup, losing this device loses them.',
  backupDownloadKit: 'Download recovery kit',
  backupCheckWords: 'Check the words',
  openIdentity: 'Open Identity and licenses',
  noIdentity: 'No identity on this device',
} as const
