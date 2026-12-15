/** The words of connecting the vault of the phone to Numen Sync, as the Numen Sync plugin of the computer says them. */
export const WORDS = {
  cloudVaults: 'Vaults in the cloud',
  noCloudVaults: 'The account has no synced vault yet.',
  connect: 'Connect',
  newSyncedVault: 'Make a new synced vault of this phone',
  getAnyway: 'Get anyway',
  cancel: 'Cancel',
  tryAgain: 'Try again',
  notesDiffer: (count: number): string =>
    count === 1
      ? '1 note differs from the vault in the cloud. Get it anyway?'
      : `${count} notes differ from the vault in the cloud. Get it anyway?`,
} as const
