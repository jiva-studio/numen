import { onBeforeUnmount, shallowRef, watch } from 'vue'
import { createJoinLink, type JoinLink, type LinkCalls } from '@/features/identity-link'

export interface IdentityJoinOptions {
  getCalls: () => LinkCalls
  canJoin: () => boolean
  onLinked: () => void
}

/**
 * The link of this device to an identity of another device: made when the person chooses it, ended when it closes
 * or when `canJoin` turns false (the section has an identity that cannot be replaced, or another dialog is open).
 */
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
