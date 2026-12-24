/** The words of switching between the vaults of the phone. */
export const WORDS = {
  vaults: 'Vaults',
  newVault: 'New vault',
  newVaultName: 'Vault',
  openNow: 'Open now',
  notOnPhone: 'Not on this phone',
  turnOnSync: 'Turn on sync',
  backupTitle: 'Back up your identity',
  backupText:
    'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
  empty: 'No vaults yet',
  loading: 'Loading vaults',
  syncedNotListed: 'Could not list the synced vaults',
  settings: 'Settings',
  usage: (percent: number, day: string): string => `Subscription, ${percent}% used, resets ${day}`,
} as const
