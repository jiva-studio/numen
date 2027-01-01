import { Table } from '@lezer/markdown'
import type { EditorExtensionRegistration } from '@numen/plugin-sdk'
import { getGrid, moveBlock } from './ui/grid'
import { copySelection } from './ui/copy'
import { theme } from './ui/theme'

export const tableExtension: EditorExtensionRegistration = {
  id: 'tables',
  syntax: Table,
  widgets: [
    {
      node: 'Table',
      display: 'block',
      isPersistent: true,
      create: getGrid,
      map: moveBlock,
    },
  ],
  extension: [theme, copySelection],
}
