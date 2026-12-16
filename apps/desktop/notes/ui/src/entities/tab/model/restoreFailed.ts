import type { Component } from 'vue'
import { formatError } from '@/shared/api/errors'
import type { JsonValue } from '@/shared/api/json'
import type { AnyTabKind, TabKind } from '../lib/kinds'
/** What a tab holds in place of a saved tab that could not be restored. */
export interface RestoreFailedState {
  readonly kind: string
  readonly targetPath: string
  readonly saved: JsonValue | undefined
  readonly message: string
}

/**
 * The tab kind substituted for a saved tab whose own kind failed to open it. It keeps the kind,
 * the path and the saved state, so the next window start tries the tab again. `pane` draws the
 * placeholder.
 */
export const createRestoreFailedKind = (
  pane: Component,
  kind: string,
  title: string | undefined,
  error: unknown,
): AnyTabKind => {
  const restoreFailed: TabKind<RestoreFailedState> = {
    kind,
    open: (targetPath: string, _id: string, saved?: JsonValue): RestoreFailedState => ({
      kind,
      targetPath,
      saved,
      message: formatError(error),
    }),
    pane,
    getTitle: (state) => title || state.targetPath.split('/').pop() || kind,
    address: {
      getState: (state) => state.saved,
      getOpenTab: (state) => ({ path: state.targetPath }),
      getIdentity: (targetPath: string) => targetPath,
    },
  }
  return restoreFailed
}
