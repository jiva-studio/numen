import { createCoreTransport } from '@numen/core-client/testing'
import { getNow } from '@numen/ui'

interface Entry {
  readonly time: number
  readonly kind: 'write' | 'create' | 'move' | 'remove'
  readonly path: string
  readonly pathBefore?: string
  readonly caller?: string
  readonly callerName?: string
  readonly changeSet?: string
  readonly revertsChangeSet?: string
  readonly isReverted?: boolean
}

const MINUTE = 60_000

const getTime = (daysAgo: number, hours: number, minutes: number): number => {
  const day = new Date(getNow())
  day.setDate(day.getDate() - daysAgo)
  return day.setHours(hours, minutes, 0, 0)
}

const AGENT = { caller: 'org.example.agent', callerName: 'Vault tools' }

const getRecentTime = (minutesAgo: number): number =>
  Math.max(getNow() - minutesAgo * MINUTE, getTime(0, 0, 0))

const createEntries = (): readonly Entry[] => {
  return [
    { time: getRecentTime(2), kind: 'write', path: 'Projects/Atlas.md' },
    { time: getRecentTime(4), kind: 'write', path: 'Projects/Atlas.md' },
    {
      time: getRecentTime(9),
      kind: 'write',
      path: 'Projects/Launch checklist.md',
      ...AGENT,
      changeSet: 'badges',
    },
    {
      time: getRecentTime(9),
      kind: 'write',
      path: 'Projects/Atlas decisions.md',
      ...AGENT,
      changeSet: 'badges',
    },
    {
      time: getRecentTime(10),
      kind: 'write',
      path: 'People/Anna Weber.md',
      ...AGENT,
      changeSet: 'badges',
    },
    {
      time: getRecentTime(10),
      kind: 'move',
      path: 'People/Anna Weber.md',
      pathBefore: 'Anna Weber.md',
      ...AGENT,
      changeSet: 'badges',
    },
    {
      time: getRecentTime(10),
      kind: 'create',
      path: 'Anna Weber.md',
      ...AGENT,
      changeSet: 'badges',
    },
    { time: getRecentTime(14), kind: 'create', path: 'Ideas/Saved areas on the map.md' },
    { time: getTime(1, 21, 40), kind: 'write', path: 'Reading/The Design of Everyday Things.md' },
    {
      time: getTime(1, 18, 5),
      kind: 'move',
      path: 'Recipes/Red lentil dal.md',
      pathBefore: 'Ideas/Red lentil dal.md',
    },
    {
      time: getTime(1, 12, 31),
      kind: 'write',
      path: 'Recipes/Shakshuka.md',
      changeSet: 'undo-dinners',
      revertsChangeSet: 'dinners',
    },
    {
      time: getTime(1, 12, 31),
      kind: 'write',
      path: 'Recipes/Weeknight dinners.md',
      changeSet: 'undo-dinners',
      revertsChangeSet: 'dinners',
    },
    {
      time: getTime(1, 12, 28),
      kind: 'write',
      path: 'Recipes/Shakshuka.md',
      ...AGENT,
      changeSet: 'dinners',
      isReverted: true,
    },
    {
      time: getTime(1, 12, 28),
      kind: 'write',
      path: 'Recipes/Weeknight dinners.md',
      ...AGENT,
      changeSet: 'dinners',
      isReverted: true,
    },
    {
      time: getTime(1, 9, 15),
      kind: 'remove',
      path: '.trash/Old packing list.md',
      pathBefore: 'Travel/Old packing list.md',
    },
    {
      time: getTime(4, 17, 52),
      kind: 'move',
      path: 'Travel/Lisbon in April.md',
      pathBefore: 'Travel/Lisbon.md',
    },
    { time: getTime(4, 16, 20), kind: 'write', path: 'Projects/Kitchen renovation.md' },
    {
      time: getTime(4, 10, 3),
      kind: 'write',
      path: 'Journal/2027 goals.md',
      caller: 'org.example.proofreading',
      callerName: 'Proofreading',
    },
    { time: getTime(9, 19, 44), kind: 'write', path: 'Reading/Thinking in Systems.md' },
    { time: getTime(9, 11, 8), kind: 'create', path: 'Projects/Hiring.md' },
    { time: getTime(9, 8, 30), kind: 'write', path: 'Meetings/1-1 with Anna.md' },
  ]
}

export const listHistory = (before: bigint, limit: number) => {
  const entries = createEntries()
  return entries
    .map(({ time, ...entry }, at) => ({
      ...entry,
      id: BigInt(entries.length - at),
      timeUnixMs: BigInt(time),
    }))
    .filter(({ id }) => before === 0n || id < before)
    .slice(0, limit)
}

/** A core that lists the changes of the notebook, and none of any other vault. */
export const createHistoryTransport = () =>
  createCoreTransport({
    history: {
      listChanges: (request) => ({
        changes: request.vaultId === 'notebook' ? listHistory(request.before, request.limit) : [],
      }),
    },
  })
