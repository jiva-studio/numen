import { File, FileHeadphone, FileImage, FilePlus, FileText } from '@lucide/vue'
import type { Component } from 'vue'
import type { RowKind } from './ListRow.types'

/** The icon each kind of row is marked with; `create` marks a row that makes a new file. */
export const KIND_ICONS: Readonly<Record<RowKind, Component>> = {
  text: FileText,
  document: File,
  image: FileImage,
  audio: FileHeadphone,
  other: File,
  create: FilePlus,
}
