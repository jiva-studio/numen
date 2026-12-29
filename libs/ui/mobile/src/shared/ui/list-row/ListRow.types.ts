import type { Component } from 'vue'

/** The kind of a row item, which picks its icon: a text, a document, a picture, a recording, or anything else. */
export type RowKind = 'text' | 'document' | 'image' | 'audio' | 'other'

/**
 * The words and the icon of a row. `detail` and `when` are at the end of the line of the title: a long `detail` is cut,
 * and the time `when` after it is always shown in full.
 */
export interface ListRowProps {
  title: string
  meta?: string
  detail?: string
  when?: string
  kind?: RowKind
  icon?: Component
  isAbsent?: boolean
  absentLabel?: string
  isSearchResult?: boolean
  hasLeadingIcon?: boolean
  excerpt?: readonly { readonly text: string; readonly isMatch: boolean }[] | undefined
}
