/** Invented running plugins for the stories of the indicator. */
import type { PluginProcess } from '../types'

export const NOW = Date.UTC(2026, 10, 13, 9, 30, 0)
const MINUTE = 60_000

const HEALTHY = { health: 'ok', healthText: '' } as const

const STARTED_BY_SETTINGS = { requester: 'Settings', reason: 'list tools' } as const

/**
 * Made-up plugins, one per state: in use, idle, about to stop, inside the core, and unhealthy.
 */
export const PLUGINS: readonly PluginProcess[] = [
  {
    pluginId: 'org.example.atlas',
    pluginName: 'Atlas',
    details: [],
    startTime: NOW - 42 * MINUTE,
    lastUseTime: NOW - 2_000,
    leaseCount: 2,
    isInProcess: false,
    startedBy: { requester: 'Search', reason: 'search by meaning' },
    holders: [
      { requester: 'Search', reason: 'search by meaning' },
      { requester: 'Orchard keeper', reason: 'call tool find_place' },
    ],
    ...HEALTHY,
  },
  {
    pluginId: 'org.example.gazette',
    pluginName: 'Gazette',
    details: [],
    startTime: NOW - 5 * MINUTE,
    lastUseTime: NOW - 57_000,
    leaseCount: 0,
    isInProcess: false,
    idleStopTime: NOW + 122_000,
    startedBy: STARTED_BY_SETTINGS,
    holders: [],
    ...HEALTHY,
  },
  {
    pluginId: 'org.example.ledger',
    pluginName: 'Ledger',
    details: [],
    startTime: NOW - 3 * 60 * MINUTE,
    lastUseTime: NOW - 3 * MINUTE - 10_000,
    leaseCount: 0,
    isInProcess: false,
    idleStopTime: NOW - 10_000,
    startedBy: { requester: 'Events', reason: 'deliver onStartup' },
    holders: [],
    ...HEALTHY,
  },
  {
    pluginId: 'org.example.maps',
    pluginName: 'Maps',
    details: [],
    startTime: NOW - 20 * MINUTE,
    lastUseTime: NOW - 4_000,
    leaseCount: 1,
    isInProcess: false,
    startedBy: { requester: 'Commands', reason: 'run command maps.open' },
    holders: [{ requester: 'Maps', reason: 'task: Draw the tiles' }],
    health: 'error',
    healthText: 'The map server does not answer since the last restart of the tile service',
  },
  {
    pluginId: 'org.example.words',
    pluginName: 'Words',
    details: [],
    startTime: NOW - 3 * 60 * MINUTE,
    lastUseTime: NOW - 3 * 60 * MINUTE,
    leaseCount: 1,
    isInProcess: true,
    startedBy: STARTED_BY_SETTINGS,
    holders: [STARTED_BY_SETTINGS],
    ...HEALTHY,
  },
]
