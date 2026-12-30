import type { Ref } from 'vue'
import type { Vault } from '../lib/vault'

/** Returns what gives the open vault its new name when it is the one renamed. */
export function createRenameFollower(open: Ref<Vault>): (renamed: Vault) => void {
  return (renamed) => {
    if (open.value.id === renamed.id) open.value = renamed
  }
}
