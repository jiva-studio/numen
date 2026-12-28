/** The tab kinds the plugins bring into the window: the kinds they declare, their readers, and their note tabs. */
export { createCustomTabKind, createReaderTabKind, pickCustomTabParts } from './customTabKind'
export { createKindTitleReader } from './kindTitle'
export { isNoteEditorKind } from './customTabBuffer'
export { createViewStateFactory } from './noteEditorViewState'
export { createDeclaredTabKind, isDeclaredTabKind } from './pluginTabKind'
export { getReaderKindId, type AnyTabKind, type SourceReader, type TabKind } from './tabKinds'
export { useCapturedError } from './pane/pluginView'
export type { NoteBuffer, NoteReader, NoteWriter } from './noteHost'
