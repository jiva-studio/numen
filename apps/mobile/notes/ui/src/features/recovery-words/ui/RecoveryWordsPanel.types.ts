/** What the backup panel draws: the backup state of the identity, the words while shown and the check of three. */
export interface RecoveryWordsPanelProps {
  readonly isBackedUp: boolean
  readonly step: 'hidden' | 'words' | 'check'
  readonly purpose: 'show' | 'check'
  readonly shown: readonly string[]
  readonly positions: readonly number[]
  readonly entered: Readonly<Record<number, string>>
  readonly wrong: readonly number[]
  readonly isBusy: boolean
}
