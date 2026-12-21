import type { Ref } from 'vue'

export type SubscriptionRole = 'owner' | 'member'

/** The state and actions of cloud data deletion and export, passed to the subscription card. */
export interface AccountData {
  readonly state: {
    readonly hasIdentity: Readonly<Ref<boolean | undefined>>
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
