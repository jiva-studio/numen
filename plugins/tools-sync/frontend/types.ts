import type { Ref, ShallowRef } from 'vue'

export type SubscriptionRole = 'owner' | 'member'

/** The state and actions of cloud data deletion and export, passed to the subscription card. */
export interface AccountData {
  readonly state: {
    readonly isDeleted: Readonly<Ref<boolean>>
    readonly isBusy: Readonly<Ref<boolean>>
    readonly problem: Readonly<Ref<string>>
    readonly isExporting: Readonly<Ref<boolean>>
  }
  readonly actions: {
    load(): Promise<boolean>
    remove(): Promise<boolean>
    exportData(): Promise<boolean>
  }
}

/** The narrow slice of the sync status stream that subscription polling and identity checks read. */
export interface SyncStatusHint {
  readonly change: Readonly<
    ShallowRef<
      | {
          readonly status: {
            readonly hasIdentity: boolean
            readonly subscriptionChanges: number
          }
        }
      | undefined
    >
  >
  refresh(): void
}
