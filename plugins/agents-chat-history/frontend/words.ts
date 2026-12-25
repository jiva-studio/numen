/** The texts of the settings panel of the plugin. */
export const WORDS = {
  keepChats: 'Keep chats',
  allVaults: 'All vaults on this device',
  apply: 'Apply',
  cancel: 'Cancel',
  close: 'Close',
  retry: 'Retry',
  countIncomplete: 'The count is incomplete. Check that all vaults are available and try again.',
  notLoaded: (reason: string): string => `Setting not loaded: ${reason}`,
  notSaved: (reason: string): string => `Setting not saved: ${reason}`,
  affectedChats: (count: number): string =>
    `${count} ${count === 1 ? 'chat' : 'chats'} will be deleted across all vaults on this device.`,
} as const
