/** A kind of data that syncs beside the notes, with its texts by language and its switch on this phone. */
export interface SyncedDataEntry {
  readonly owner: string
  readonly id: string
  readonly titles: Readonly<Record<string, string>>
  readonly descriptions: Readonly<Record<string, string>>
  readonly isOn: boolean
}
