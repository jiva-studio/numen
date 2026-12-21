/** The words of connecting the vault of the phone to Numen Sync, as the Numen Sync plugin of the computer says them. */
export const WORDS = {
  notesDiffer: (count: number): string =>
    count === 1
      ? '1 note differs from the vault in the cloud. Get it anyway?'
      : `${count} notes differ from the vault in the cloud. Get it anyway?`,
} as const
