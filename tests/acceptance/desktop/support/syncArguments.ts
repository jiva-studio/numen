/** Parses arguments used in desktop Sync scenarios. */
const ADDRESS_PATTERN = /^(?:the|its) vault "([^"]+)"$/

export type ComputerName = 'first' | 'second'

export interface Holder {
  readonly computer: ComputerName
  readonly vault: string | undefined
}

export const parseComputer = (text: string): ComputerName => {
  if (text === 'the person') return 'first'
  if (text === 'the second computer') return 'second'
  throw new Error(`"${text}" does not name a computer: use the person or the second computer`)
}

/** The vault in "the vault "Name"" or "its vault "Name"". */
export const parseOwnedVault = (text: string): string => {
  const match = ADDRESS_PATTERN.exec(text)
  if (match?.[1] === undefined) throw new Error(`"${text}" does not name a vault: write the vault "Name" or its vault "Name"`)
  return match[1]
}

/** Who has a note: the second computer, or the vault of the person. */
export const parseHolder = (text: string): Holder => {
  if (text === 'the second computer') return { computer: 'second', vault: undefined }
  return { computer: 'first', vault: parseOwnedVault(text) }
}

/** The vault after "in", or no vault where the step names none. */
export const parseInside = (text: string): string | undefined => {
  const trimmed = text.trim()
  return trimmed === '' ? undefined : parseOwnedVault(trimmed.replace(/^in /, ''))
}

/** How long a step waits for a note, and the vault it names after the wait, if any. */
export interface Wait {
  readonly seconds: number | undefined
  readonly vault: string | undefined
}

export const parseWait = (text: string): Wait => {
  const match = /^(?: within "(\d+)" seconds)?(.*)$/.exec(text)
  return { seconds: match?.[1] === undefined ? undefined : Number(match[1]), vault: parseInside(match?.[2] ?? text) }
}

/** A number and a unit, as a scenario writes an interval. */
const INTERVAL_PATTERN = /^(\d+) (second|minute|hour)s?$/
const INTERVAL_UNITS = { second: 1, minute: 60, hour: 3600 } as const

/** The seconds a scenario names as an interval: "1 hour" is 3600 and "1 second" is 1. */
export const getIntervalSeconds = (text: string): number => {
  const found = INTERVAL_PATTERN.exec(text)
  const unit = found?.[2]
  if (found?.[1] === undefined || unit === undefined) {
    throw new Error(`"${text}" does not name an interval: write a number and a unit, such as "1 hour"`)
  }
  return Number(found[1]) * INTERVAL_UNITS[unit as keyof typeof INTERVAL_UNITS]
}

/** A plan a scenario names: the name a person reads and its size in GB. */
export interface PlanSpec {
  readonly name: string
  readonly gigabytes: number
}

const PLAN_PATTERN = /"([^"]+)" with (\d+) GB/g

/** The plans a step names, such as `"Basic" with 10 GB, "Plus" with 100 GB and "Pro" with 250 GB`, in the order of the step. */
export const parsePlans = (text: string): PlanSpec[] =>
  [...text.matchAll(PLAN_PATTERN)].map((one) => ({ name: one[1], gigabytes: Number(one[2]) }))
