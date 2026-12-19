import type { Ref } from 'vue'

/**
 * Numen Account, the plugin that carries the restore, the link and the removal of a device to the account server, as
 * the window sees it: whether it is turned on, and the call that turns it on.
 */
export interface AccountPlugin {
  readonly isEnabled: Readonly<Ref<boolean>>
  enable(): Promise<void>
}
