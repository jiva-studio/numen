/** The words of the sync of the vault of the phone, as the Numen Sync plugin of the computer says them. */
export const WORDS = {
  syncing: 'Syncing…',
  synced: 'Synced',
  syncedAt: (time: string): string => `Synced at ${time}`,
  notSyncing: 'Not syncing',
  connecting: 'Connecting…',
  needsAttention: 'Needs attention',
  paused: 'Paused',
  updatingKey: 'Updating Sync key',
  cloudNotListed: (reason: string): string => `The cloud vaults could not be listed: ${reason}`,
  notConnected: (reason: string): string => `The vault could not be connected: ${reason}`,
} as const
