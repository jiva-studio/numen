/** The words of the settings screen of the phone. */
export const WORDS = {
  settings: 'Settings',
  /** A line that keeps the height of its row while its text is not known. */
  emptyLine: '\u00a0',
  back: 'Back',
  done: 'Done',
  delete: 'Delete',
  dismiss: 'Dismiss',
  showLess: 'Show less',
  more: (count: number): string => `+${count} more`,
  identity: 'Identity',
  identityShort: (short: string): string => `Identity ${short}`,
  recoveryWords: 'Recovery words',
  theme: 'Theme',
  systemTheme: 'Numen',
  themeDetail: (name: string): string => `${name} theme`,
  tabTransition: 'Tab transition',
  tabTransitionDetail: 'How one tab gives way to the next',
  standard: 'Standard',
  simple: 'Simple',
  onThisPhone: 'On this phone',
  inTheCloud: 'In the cloud',
  notOnPhone: 'Not on this phone',
  syncing: 'Syncing',
  turnOnSync: 'Turn on sync',
  onlyOnPhone: 'Only on this phone',
  removeFromPhone: 'Remove from this phone',
  newVault: 'New vault',
  vaultName: 'Vault',
  cancel: 'Cancel',
  tryAgain: 'Try again',
  create: 'Create',
  semanticSearch: 'Semantic search',
  semanticSearchOn: 'Semantic search on',
  semanticSearchOff: 'Semantic search off',
  storedVectors: 'Stored vectors',
  inUse: 'In use',
  dictationLanguage: 'Dictation language',
  findLanguage: 'Find a language',
  findTheme: 'Find a theme',
  automatic: 'Automatic',
  // The identity and Numen Account, as the phone features and the desktop say them.
  noIdentity:
    'Sync needs an identity on this phone: a new one, or the identity of your computer from its 12 recovery words.',
  createIdentity: 'Create identity',
  createIdentityDetail: 'When you create it, write down the 12 recovery words.',
  restoreFromWords: 'Restore from words',
  restoreFromWordsDetail: 'Type the 12 words',
  restoreHint: 'Enter your 12 recovery words.',
  restore: 'Restore',
  replaceTitle: 'Replace the identity of this device?',
  replaceText:
    'The identity of this device has no backup. Its free use of chat, dictation and semantic search goes with it.',
  replace: 'Replace',
  yourWords: 'Your recovery words',
  wordsHint: 'Save the 12 words outside this phone, in order: in a password manager, or on paper.',
  nobodyRecovers:
    'Neither Numen nor support can recover these words. If you lose the words and all your devices, you lose access to your cloud vaults.',
  save: 'Save',
  copy: 'Copy',
  written: 'Written down',
  backupTitle: 'Back up your identity',
  backupText:
    'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
  checkWords: 'Check the words',
  checkHint: (positions: readonly number[]): string =>
    `Enter words ${positions
      .slice(0, -1)
      .map((position) => `#${position}`)
      .join(', ')} and #${positions.at(-1) ?? ''} from your record.`,
  checkWord: (position: number): string => `Word ${position}`,
  continue: 'Continue',
  wrongWords: 'Some words are not valid.',
  wordsChecked: 'Recovery words checked',
  noKeptWords: 'This device keeps no recovery words.',
  devices: 'Devices',
  thisDevice: 'This device',
  deviceLinked: (date: string): string => `Linked ${date}`,
  deviceJoined: (name: string, date: string): string =>
    `${name} joined the identity ${date}. If it was not you, restore with the recovery words.`,
  deviceJoinedWithWords: (name: string, date: string): string =>
    `${name} joined the identity with the recovery words ${date}. If it was not you, someone has your recovery words.`,
  deviceRemoving: 'Removing',
  deviceRemoved: 'Removed',
  deviceRemovalFailed: (reason: string): string => `Not removed: ${reason}`,
  removeDevice: 'Remove',
  removeDeviceTitle: 'Remove this device?',
  removeDeviceWarning: (name: string): string =>
    `${name} will lose access. The files on the device stay.`,
  deleteIdentity: 'Delete identity',
  deleteIdentityTitle: 'Delete the identity from this device?',
  deleteIdentityDetail: 'Only on this phone; notes and other devices stay',
  deleteIdentityWarning:
    'Numen removes the key of this identity from this device. Your vaults and notes stay here, and the other devices linked to this identity keep it. To bring it back, link this device again from one of them, or enter the 12 words or the two sheets of the recovery kit. Without them this identity cannot be restored.',
  deleteCloudData: 'Delete cloud data',
  deleteCloudDataDetail: 'Your account and vault copies on our servers',
  deleteCloudDataWarning: (role: 'owner' | 'member' | ''): string =>
    [
      'The cloud copies of your vaults are deleted now. They cannot be restored.',
      'Your notes stay on your devices.',
      ...(role === 'owner' ? ['Your subscription is cancelled now and is not charged again.'] : []),
      ...(role === 'member'
        ? [
            'Your key is released and can be linked to another identity. The buyer’s subscription continues.',
          ]
        : []),
    ].join(' '),
  cloudDataDeleted: 'The cloud data of this identity is deleted. Syncing is stopped.',
  // The subscription, as plugins/numen-account says it; the store's lines are the phone's own.
  subscription: 'Subscription',
  noSubscriptionText: 'Your vaults on all your devices, with the Numen agent and dictation.',
  choosePlan: 'Choose a plan',
  changePlan: 'Change plan',
  currentPlan: 'Current plan',
  plan: 'Plan',
  planName: (name: string, isYearly: boolean): string =>
    `${name} ${isYearly ? 'yearly' : 'monthly'}`,
  billingPeriod: 'Billing period',
  monthly: 'Monthly',
  yearly: 'Yearly',
  pricePerPeriod: (price: string, isYearly: boolean): string =>
    `${price} / ${isYearly ? 'year' : 'month'}`,
  saveShare: (percent: number): string => `Save ${percent}%`,
  subscribe: 'Subscribe',
  switchQuestion: (name: string): string => `Switch to ${name}?`,
  switchTo: (name: string): string => `Switch to ${name}`,
  renews: 'Renews',
  ends: 'Ends',
  wontRenew: 'Won’t renew',
  renewPlan: (name: string): string => `Renew ${name}`,
  storage: 'Storage',
  used: 'used',
  resetsOn: (day: string): string => `Resets ${day}`,
  planDetail: (usageMultiple: number, size: string): string =>
    usageMultiple === 0 ? size : `${String(usageMultiple)}× usage, ${size}`,
  termsOfUse: 'Terms of Use',
  privacyPolicy: 'Privacy Policy',
  updatePaymentMethod: 'Update payment method',
  cancelSubscription: 'Cancel subscription',
  cancelQuestion: 'Cancel the subscription?',
  /** The date is empty for a subscription on hold. */
  cancelText: (date: string): string =>
    date === ''
      ? 'The vaults in the cloud can only be read. Nothing on your devices is deleted.'
      : `Your vaults keep syncing until ${date}. Then the vaults in the cloud can only be read. Nothing on your devices is deleted.`,
  keepSubscription: 'Keep subscription',
  manageInStore: 'Manage in the store',
  restorePurchases: 'Restore purchases',
  restorePurchasesDetail: 'A subscription bought with this store account',
  moveSubscriptionDetail: 'Move the subscription of this Google account to this identity',
  autoRenew: (price: string): string =>
    `${price}, renewed automatically unless you cancel at least 24 hours before the end of the period. Manage or cancel it in the store.`,
  syncProblem: 'Sync does not work',
  paymentFailed: 'Payment failed',
  paymentFailedText: (writesEnd: string): string =>
    `The payment did not go through. Changes keep syncing until ${writesEnd}; update the payment method to keep syncing.`,
  onHoldText:
    'The payment did not go through. Your vaults in the cloud can only be read. Update the payment method to sync again.',
  readOnly: 'Read only',
  readOnlyText: (deleteAt: string): string =>
    `Changes stay on this device. The cloud deletes your synced vaults on ${deleteAt}.`,
  endedPlan: (line: string, date: string): string => `${line} — ended ${date}`,
} as const
