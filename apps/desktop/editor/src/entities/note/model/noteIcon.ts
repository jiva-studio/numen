/**
 * What each note is drawn as, wherever a note is drawn: the files list, the palette and the tab it
 * opens in. A note is drawn with the icon of the tab kind the core chose to open it (FileKind.tab_kind),
 * and a note no tab kind with an icon opens as a note.
 */
import type { Component } from 'vue'
import { FileText } from '@lucide/vue'

/** The icon of a note by the tab kind that opens it, which the window finds; every note has one. */
export const getNoteIcon = (
  tabKind: string | undefined,
  findKindIcon: (tabKind: string) => Component | undefined,
): Component => (tabKind === undefined ? undefined : findKindIcon(tabKind)) ?? FileText
