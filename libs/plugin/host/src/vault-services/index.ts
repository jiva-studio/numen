/** The services of the vault a window lends to plugins, built over the core's note client. */
export { mapNoteGraph, type NoteGraphWire } from './noteGraph'
export { removeDuplicateNotes } from './noteRefs'
export { createRelations } from './relations'
export {
  CONNECTION_ROLES,
  findRelationError,
  mapBacklinks,
  mapConnection,
  mapConnectionToWire,
  roleCodes,
  writeMarker,
  type ConnectionWire,
} from './relationWords'
