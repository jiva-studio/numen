/**
 * The roles a gesture of the plex can write.
 */
import type { NoteConnectionRole } from '@numen/plugin-sdk'
import type { PlexRelation } from '../plexGraph'

/** The role a relation is written as, among the roles the host offers; undefined for a relation that is none of them. */
export function findRole(
  roles: readonly NoteConnectionRole[],
  relation: PlexRelation,
): NoteConnectionRole | undefined {
  return roles.find((role) => role === relation)
}
