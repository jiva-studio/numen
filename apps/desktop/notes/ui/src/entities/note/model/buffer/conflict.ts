/**
 * Changes of the vault under the open notes, and the text of a note that cannot be written.
 */
import type { Event, Tab } from './tab'
import type { PathRename } from '@/shared/lib/paths'
import { ERROR_MESSAGES } from './words'

function getErrorMessage(tab: Tab | undefined): string {
  const error = tab?.error
  return error ? ERROR_MESSAGES[error] : ''
}

export function createConflictCoordinator(
  dispatch: (id: string, event: Event) => void,
  getTab: (id: string) => Tab | undefined,
  getOpenIds: () => readonly string[],
) {
  const keep = (id: string): void => dispatch(id, { kind: 'keepLocal' })
  const take = (id: string): void => dispatch(id, { kind: 'takeFile' })
  const applyPathChanges = (
    paths: readonly string[],
    // Stryker disable next-line ArrayDeclaration: an entry that is not a rename names no file, and every walk over renames skips it.
    renames: readonly PathRename[] = [],
  ): void => {
    for (const id of getOpenIds()) dispatch(id, { kind: 'changed', paths, renamed: renames })
  }

  return {
    keep,
    take,
    applyPathChanges,
    getErrorMessage: (id: string) => getErrorMessage(getTab(id)),
  }
}
