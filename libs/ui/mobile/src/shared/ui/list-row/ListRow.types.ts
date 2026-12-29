import type { Component } from 'vue'

/** The kind of a row item, which picks its icon: a text, a document, a picture, a recording, or anything else. */
export type RowKind = 'text' | 'document' | 'image' | 'audio' | 'other'

export interface ListRowProps {
  title: string
  meta?: string
  /** Quiet words at the end of the row, on the line of the title; cut when they are long. */
  detail?: string
  /** The time after `detail`, never cut. */
  when?: string
  kind?: RowKind
  icon?: Component
  isAbsent?: boolean
  absentLabel?: string
  isSearchResult?: boolean
  hasLeadingIcon?: boolean
  excerpt?: readonly { readonly text: string; readonly isMatch: boolean }[] | undefined
}
