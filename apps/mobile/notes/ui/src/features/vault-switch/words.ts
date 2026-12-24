/** The words of switching between the vaults of the phone. */
export const WORDS = {
  vaults: 'Vaults',
  newVault: 'New vault',
  newVaultName: 'Vault',
  notOpened: (name: string): string => `Vault “${name}” not opened`,
  notCreated: 'Vault not created',
  openNow: 'Open now',
  notOnPhone: 'Not on this phone',
  turnOnSync: 'Turn on sync',
  empty: 'No vaults yet',
  loading: 'Loading vaults',
  settings: 'Settings',
  usage: (percent: number, day: string): string => `Subscription, ${percent}% used, resets ${day}`,
} as const
