import { onBeforeUnmount, shallowRef, watch } from 'vue'
import { createJoinLink, type JoinLink, type LinkCalls } from '@/features/identity-link'

export interface IdentityJoinOptions {
  getCalls: () => LinkCalls
  /** Whether the section may show the join dialog: it has no identity and no other dialog is open. */
  canJoin: () => boolean
  onLinked: () => void
}

/** The link of this device to an identity of another device: made when the person chooses it, ended when it closes. */
export function useIdentityJoin(options: IdentityJoinOptions) {
  const join = shallowRef<JoinLink | undefined>(undefined)

  function open(): void {
    join.value ??= createJoinLink({ getCalls: options.getCalls, onLinked: options.onLinked })
  }

  function close(): void {
    join.value?.dispose()
    join.value = undefined
  }

  watch(
    () => options.canJoin(),
    (isAllowed) => {
      if (!isAllowed) close()
    },
  )
  onBeforeUnmount(close)

  return { join, open, close }
}
