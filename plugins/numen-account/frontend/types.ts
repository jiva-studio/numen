import type { Ref } from 'vue'

export type SubscriptionRole = 'owner' | 'member'

/** Where the subscription was bought and is managed; other is a store this version does not know. */
export type SubscriptionStore = 'website' | 'googlePlay' | 'appStore' | 'other'

/** What the card gives the question it asks before it deletes the cloud data. */
export interface DeleteDialogProps {
  readonly role: SubscriptionRole | undefined
  readonly store: SubscriptionStore | undefined
  readonly isChargedAgain: boolean
  readonly onConfirm: () => void
  readonly onCancel: () => void
  readonly onOpenPage: (url: string) => void
}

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
