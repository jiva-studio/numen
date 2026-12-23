import type { Ref } from 'vue'
import { getRenamedPath, type VaultChangeEvent } from '@numen/plugin-host'

/** Sets each path of a note the event renamed to the new path of that note. */
export function followRenames(event: VaultChangeEvent, paths: readonly Ref<string | null>[]): void {
  for (const path of paths) {
    if (path.value) path.value = getRenamedPath(event.renamed ?? [], path.value) || path.value
  }
}
