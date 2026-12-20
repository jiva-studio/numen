import type { Ref } from 'vue'

/**
 * Numen Account, the plugin that runs the restore, the link and the removal of a device at the account server, as
 * the window sees it: whether it is turned on, and the call that turns it on.
 */
export interface AccountPlugin {
  readonly isEnabled: Readonly<Ref<boolean>>
  enable(): Promise<void>
}

/** What a step that waits on Numen Account while the plugin is off says, and the plugin it offers to turn on. */
export interface AccountNeed {
  readonly text: string
  readonly account: AccountPlugin
}
