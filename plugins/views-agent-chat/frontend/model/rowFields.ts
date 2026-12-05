import type {
  ConnectionHost,
  ConnectionRow,
  ConnectionRowOption,
  ConnectionRowOptionsRequest,
} from '@numen/plugin-sdk'
import { acp } from '@numen/plugin-sdk/contracts'

export const MODELS = 'llm.models'
export const REASONING = 'llm.reasoning'

export const getField = (row: ConnectionRow, optionsFrom: string) =>
  row.fields.find((field) => field.optionsFrom === optionsFrom)

export const getFieldKey = (row: ConnectionRow, optionsFrom: string): string =>
  getField(row, optionsFrom)?.key ?? ''

export async function askOptions(
  connections: ConnectionHost,
  request: Omit<ConnectionRowOptionsRequest, 'operation'>,
): Promise<readonly ConnectionRowOption[]> {
  if (!request.field || !connections.listRowOptions) return []
  return connections.listRowOptions({ operation: acp.OPERATION_TASK, ...request })
}
