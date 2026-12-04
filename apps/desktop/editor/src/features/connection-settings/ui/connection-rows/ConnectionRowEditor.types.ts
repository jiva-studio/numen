import type { ConnectionFieldInfo, RowDraft } from '@/entities/connection'
import type { SelectChoice } from '@numen/ui'
import type { InstallationConnections } from '../../model/types'

/**
 * What a row of a setting of rows is drawn from. A row of a setting that holds one row (isSingle) cannot be
 * moved or removed. connections answers the values of a row field and the types, creation and change of the
 * dialog of a new connection.
 */
export interface ConnectionRowEditorProps {
  row: RowDraft
  position: number
  count: number
  operations: readonly string[]
  choices: readonly SelectChoice[]
  reason: string
  rowFields: readonly ConnectionFieldInfo[]
  isSingle: boolean
  isHeld: boolean
  isDragging: boolean
  isDropTarget: boolean
  connections: InstallationConnections
}
