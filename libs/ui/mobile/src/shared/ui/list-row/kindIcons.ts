import { File, FileHeadphone, FileImage, FileText } from '@lucide/vue'
import type { Component } from 'vue'
import type { RowKind } from './ListRow.types'

/** The icon each kind of row is marked with. */
export const KIND_ICONS: Readonly<Record<RowKind, Component>> = {
  text: FileText,
  document: File,
  image: FileImage,
  audio: FileHeadphone,
  other: File,
}
