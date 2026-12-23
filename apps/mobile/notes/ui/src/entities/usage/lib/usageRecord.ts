import { hasResetDay, type Usage } from './usage'

/** The last usage the phone read and the identity it belongs to. */
export interface UsageRecord {
  readonly accountFingerprint: string
  readonly usage: Usage
}

/** Whether the allowance of the usage has reset by `now`, in milliseconds since the epoch. */
export const hasReset = (usage: Usage, now: number): boolean => Date.parse(usage.resetsAt) <= now

const isObject = (value: unknown): value is Readonly<Record<string, unknown>> =>
  typeof value === 'object' && value !== null

const isUsage = (value: unknown): value is Usage =>
  isObject(value) &&
  typeof value.percent === 'number' &&
  typeof value.resetsAt === 'string' &&
  hasResetDay({ percent: value.percent, resetsAt: value.resetsAt })

const isUsageRecord = (value: unknown): value is UsageRecord =>
  isObject(value) && typeof value.accountFingerprint === 'string' && isUsage(value.usage)

/** Parses the text of a record; undefined when it holds none. */
export function parseUsageRecord(text: string | null): UsageRecord | undefined {
  if (text === null || text === '') return undefined
  try {
    const value: unknown = JSON.parse(text)
    return isUsageRecord(value) ? value : undefined
  } catch {
    // A text that is not JSON holds no record.
    return undefined
  }
}
